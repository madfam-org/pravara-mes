package edge

import (
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/madfam-org/pravara-mes/apps/machine-adapter/internal/adapters"
	"github.com/madfam-org/pravara-mes/packages/sparkplug"
)

type lifecycleObserver struct {
	record       sparkplug.JobLifecycleObservation
	previousFile string
	lastPoll     time.Time
	maxGap       time.Duration
	start        time.Time
	lastElapsed  time.Duration
	closed       bool
}

type timedJobSample struct {
	observation *adapters.PrinterJobObservation
	at          time.Time
}

// armLifecycle observes only controllers that supply a fresh, complete job
// sample. A previous job using the same controller filename is ambiguous,
// even when the bytes just uploaded have the expected digest.
func (d *device) armLifecycleLocked(cmd sparkplug.DeviceCommand, baseline timedJobSample, bornIn uint64, now time.Time, maxGap time.Duration) {
	previous := baseline.observation
	_, enabled := d.values[sparkplug.MetricJobLifecycleObservation]
	if !enabled || previous == nil || previous.Status != adapters.PrinterIdle || fileMatches(previous.File, d.job.file) ||
		baseline.at.After(now) || now.Sub(baseline.at) > maxGap ||
		bornIn == 0 || bornIn != d.bornIn || !d.online {
		return
	}
	id, err := uuid.Parse(cmd.ID)
	if err != nil || id == uuid.Nil || id.String() != cmd.ID || d.job.id == "" || len(d.job.id) > 128 {
		return
	}
	sha := strings.ToLower(cmd.ArtifactSHA256)
	bytes, err := hex.DecodeString(sha)
	if err != nil || len(bytes) != 32 {
		return
	}
	observer, err := uuid.NewRandom()
	if err != nil {
		return
	}
	d.job.lifecycle = &lifecycleObserver{
		record: sparkplug.JobLifecycleObservation{
			CommandID: cmd.ID, JobID: d.job.id, ObserverID: observer.String(), ArtifactSHA256: sha,
		},
		previousFile: previous.File,
		lastPoll:     now,
		maxGap:       maxGap,
	}
}

// observeLifecycleLocked reads job evidence independently of legacy Job/Status,
// which deliberately represents a paused job as printing.
func (d *device) observeLifecycleLocked(sample *adapters.PrinterJobObservation, now time.Time, changed *[]sparkplug.MetricName) {
	observer := d.job.lifecycle
	if observer == nil || observer.closed {
		return
	}
	if sample == nil || now.Before(observer.lastPoll) || now.Sub(observer.lastPoll) > observer.maxGap {
		d.interruptLifecycleLocked(now, changed)
		return
	}
	observer.lastPoll = now
	if sample.File != d.job.file {
		// An unchanged idle baseline is normal before the requested file
		// appears. Once printing is observed, any file ambiguity closes it.
		if !observer.start.IsZero() || sample.File != observer.previousFile || sample.Status != adapters.PrinterIdle {
			d.interruptLifecycleLocked(now, changed)
		}
		return
	}
	if observer.start.IsZero() {
		if sample.State != adapters.JobStatePrinting {
			d.interruptLifecycleLocked(now, changed)
			return
		}
		observer.start = now
		d.emitLifecycleLocked(sparkplug.JobLifecycleStarted, now, changed)
		return
	}

	switch sample.State {
	case adapters.JobStatePrinting:
		if observer.record.Phase == sparkplug.JobLifecyclePaused {
			d.emitLifecycleLocked(sparkplug.JobLifecycleResumed, now, changed)
		}
	case adapters.JobStatePaused:
		if observer.record.Phase != sparkplug.JobLifecyclePaused {
			d.emitLifecycleLocked(sparkplug.JobLifecyclePaused, now, changed)
		}
	case adapters.JobStateComplete:
		if observer.record.Phase == sparkplug.JobLifecyclePaused {
			// Completion after an observed pause needs an observed resume.
			d.interruptLifecycleLocked(now, changed)
			return
		}
		d.finishLifecycleLocked(sparkplug.JobLifecycleCompleted, now, changed)
	case adapters.JobStateFailed:
		d.finishLifecycleLocked(sparkplug.JobLifecycleFailed, now, changed)
	case adapters.JobStateCancelled:
		d.finishLifecycleLocked(sparkplug.JobLifecycleCancelled, now, changed)
	default:
		d.interruptLifecycleLocked(now, changed)
	}
}

func (d *device) finishLifecycleLocked(phase sparkplug.JobLifecyclePhase, now time.Time, changed *[]sparkplug.MetricName) {
	if d.job.lifecycle == nil || d.job.lifecycle.closed {
		return
	}
	d.job.lifecycle.closed = true
	if !d.job.lifecycle.start.IsZero() {
		d.emitLifecycleLocked(phase, now, changed)
	}
}

func (d *device) interruptLifecycleLocked(now time.Time, changed *[]sparkplug.MetricName) {
	d.finishLifecycleLocked(sparkplug.JobLifecycleInterrupted, now, changed)
}

func (d *device) clearJobSampleLocked() {
	d.lastJobSample = timedJobSample{}
	d.lifecycleEpoch++
}

func (n *Node) jobPollGap(d *device) {
	d.mu.Lock()
	var changed []sparkplug.MetricName
	d.interruptLifecycleLocked(n.now(), &changed)
	d.clearJobSampleLocked()
	d.mu.Unlock()
	if len(changed) > 0 {
		n.publishDevice(d, changed)
	}
}

// abandonLifecycleLocked is used when a report cannot be published in its
// original Sparkplug session. Birth and reconnect must not replay it.
func (d *device) abandonLifecycleLocked() {
	d.job.lifecycle = nil
	if _, enabled := d.values[sparkplug.MetricJobLifecycleObservation]; enabled {
		d.lifecycleEpoch++
		d.values[sparkplug.MetricJobLifecycleObservation] = nil
		delete(d.stamps, sparkplug.MetricJobLifecycleObservation)
	}
}

func (d *device) emitLifecycleLocked(phase sparkplug.JobLifecyclePhase, now time.Time, changed *[]sparkplug.MetricName) {
	observer := d.job.lifecycle
	elapsed := now.Sub(observer.start)
	if elapsed < 0 || (observer.record.Sequence > 0 && elapsed <= observer.lastElapsed) {
		observer.closed = true
		return
	}
	observer.record.Sequence++
	observer.record.Phase = phase
	observer.record.ElapsedNS = strconv.FormatInt(elapsed.Nanoseconds(), 10)
	observer.record.ObservedAt = now.UTC().Format(time.RFC3339Nano)
	observer.lastElapsed = elapsed
	body, err := json.Marshal(observer.record)
	if err != nil {
		observer.closed = true
		return
	}
	d.stamps[sparkplug.MetricJobLifecycleObservation] = now
	d.setLocked(sparkplug.MetricJobLifecycleObservation, string(body), changed)
}

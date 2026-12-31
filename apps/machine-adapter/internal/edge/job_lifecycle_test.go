package edge

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/madfam-org/pravara-mes/apps/machine-adapter/internal/adapters"
	"github.com/madfam-org/pravara-mes/packages/sparkplug"
)

const (
	lifecycleCommandID = "00000000-0000-4000-8000-0000000000d1"
	lifecycleTaskID    = "00000000-0000-4000-8000-0000000000d2"
)

func TestMoonrakerLifecycleNativePolling(t *testing.T) {
	r := newRig(t, func(cfg *Config) {
		for i := range cfg.Devices {
			cfg.Devices[i].JobLifecycleObservations = true
		}
	})
	r.host.publishState(true, uint64(time.Now().UnixMilli()))
	r.start()
	h := r.host
	db, mark := h.waitFor("Moonraker DBIRTH", 0, func(m message) bool {
		return h.is(m, sparkplug.DBIRTH, "VORON-01")
	})
	require.True(t, h.hasValue(db, sparkplug.MetricJobLifecycleObservation, nil))
	bambu, _ := h.waitFor("Bambu DBIRTH", 0, func(m message) bool {
		return h.is(m, sparkplug.DBIRTH, "A1-01")
	})
	_, hasLifecycle := h.value(bambu, sparkplug.MetricJobLifecycleObservation)
	require.False(t, hasLifecycle, "only Moonraker provides lifecycle observations")

	gcode := []byte("; lifecycle fixture\nG28\n")
	artifactDigest := digest(gcode)
	h.command("VORON-01", sparkplug.DeviceCommand{
		ID: lifecycleCommandID, TaskID: lifecycleTaskID, Name: sparkplug.CommandStartJob,
		ArtifactURL: r.serve("/lifecycle.gcode", gcode), ArtifactSHA256: artifactDigest, ArtifactMediaType: "text/x-gcode",
	})
	var wires []string
	var observerID string
	var lastElapsed int64
	wait := func(phase sparkplug.JobLifecyclePhase) {
		t.Helper()
		var observed sparkplug.JobLifecycleObservation
		frame, next := h.waitFor(string(phase)+" observation", mark, func(m message) bool {
			if !h.is(m, sparkplug.DDATA, "VORON-01") {
				return false
			}
			raw, ok := h.value(m, sparkplug.MetricJobLifecycleObservation)
			wire, isString := raw.(string)
			if !ok || !isString {
				return false
			}
			require.NoError(t, json.Unmarshal([]byte(wire), &observed))
			if observed.Phase != phase {
				return false
			}
			wires = append(wires, wire)
			return true
		})
		mark = next + 1
		require.True(t, h.hasValue(frame, sparkplug.MetricJobID, lifecycleTaskID))
		require.Equal(t, lifecycleCommandID, observed.CommandID)
		require.Equal(t, lifecycleTaskID, observed.JobID)
		require.Equal(t, artifactDigest, observed.ArtifactSHA256)
		require.Equal(t, uint64(len(wires)), observed.Sequence)
		require.True(t, strings.HasSuffix(observed.ObservedAt, "Z"))
		_, err := time.Parse(time.RFC3339Nano, observed.ObservedAt)
		require.NoError(t, err)
		elapsed, err := strconv.ParseInt(observed.ElapsedNS, 10, 64)
		require.NoError(t, err)
		if phase == sparkplug.JobLifecycleStarted {
			id, err := uuid.Parse(observed.ObserverID)
			require.NoError(t, err)
			require.Equal(t, id.String(), observed.ObserverID)
			require.NotEqual(t, uuid.Nil, id)
			observerID = observed.ObserverID
			require.Zero(t, elapsed)
			for _, earlier := range h.messages()[:mark-1] {
				if value, ok := h.value(earlier, sparkplug.MetricJobLifecycleObservation); ok {
					require.Nil(t, value, "no transition before the first matching native printing sample")
				}
			}
		} else {
			require.Equal(t, observerID, observed.ObserverID)
			require.Greater(t, elapsed, lastElapsed)
		}
		lastElapsed = elapsed
	}
	wait(sparkplug.JobLifecycleStarted)
	h.command("VORON-01", sparkplug.DeviceCommand{ID: uuid.NewString(), Name: sparkplug.CommandPause})
	wait(sparkplug.JobLifecyclePaused)
	h.command("VORON-01", sparkplug.DeviceCommand{ID: uuid.NewString(), Name: sparkplug.CommandResume})
	wait(sparkplug.JobLifecycleResumed)
	for i := 0; i < 4; i++ {
		r.voron.Tick()
	}
	wait(sparkplug.JobLifecycleCompleted)
	encoded, err := json.Marshal(wires)
	require.NoError(t, err)
	fmt.Printf("MOONRAKER_LIFECYCLE_WIRES %s\n", encoded)
}

func TestJobLifecycleWithholdsDiscontinuousAndAmbiguousSamples(t *testing.T) {
	now := time.Now()
	const file = "verified.gcode"
	command := sparkplug.DeviceCommand{ID: lifecycleCommandID, ArtifactSHA256: strings.Repeat("d", 64)}
	idle := &adapters.PrinterJobObservation{Status: adapters.PrinterIdle}
	baseline := timedJobSample{observation: idle, at: now}
	printing := &adapters.PrinterJobObservation{File: file, Status: adapters.PrinterPrinting, State: adapters.JobStatePrinting}
	paused := &adapters.PrinterJobObservation{File: file, Status: adapters.PrinterPaused, State: adapters.JobStatePaused}
	completed := &adapters.PrinterJobObservation{File: file, Status: adapters.PrinterIdle, State: adapters.JobStateComplete}
	newFixture := func() *device {
		return &device{
			job:    jobState{id: lifecycleTaskID, file: file, status: sparkplug.JobQueued},
			online: true, bornIn: 1,
			values: map[sparkplug.MetricName]any{
				sparkplug.MetricJobID: lifecycleTaskID, sparkplug.MetricJobLifecycleObservation: nil,
			},
			stamps: map[sparkplug.MetricName]time.Time{},
		}
	}
	observe := func(t *testing.T, d *device, sample *adapters.PrinterJobObservation, at time.Time, phase sparkplug.JobLifecyclePhase) {
		t.Helper()
		var changed []sparkplug.MetricName
		d.observeLifecycleLocked(sample, at, &changed)
		if phase == "" {
			require.Empty(t, changed)
			return
		}
		require.Equal(t, []sparkplug.MetricName{sparkplug.MetricJobLifecycleObservation}, changed)
		var record sparkplug.JobLifecycleObservation
		require.NoError(t, json.Unmarshal([]byte(d.values[changed[0]].(string)), &record))
		require.Equal(t, phase, record.Phase)
	}

	for _, tc := range []struct {
		name   string
		sample *adapters.PrinterJobObservation
		delay  time.Duration
		pause  bool
	}{
		{"lost poll or missing native fields", nil, 2 * time.Second, false},
		{"unexpected file", &adapters.PrinterJobObservation{File: "other/verified.gcode", State: adapters.JobStatePrinting}, 2 * time.Second, false},
		{"silent polling gap", completed, 10 * time.Second, false},
		{"completion without resume", completed, 3 * time.Second, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newFixture()
			d.armLifecycleLocked(command, baseline, 1, now, 5*time.Second)
			observe(t, d, printing, now.Add(time.Second), sparkplug.JobLifecycleStarted)
			if tc.pause {
				observe(t, d, paused, now.Add(2*time.Second), sparkplug.JobLifecyclePaused)
			}
			observe(t, d, tc.sample, now.Add(tc.delay), sparkplug.JobLifecycleInterrupted)
			observe(t, d, completed, now.Add(11*time.Second), "")
			metrics, err := d.birthMetricsLocked(now.Add(12 * time.Second))
			require.NoError(t, err)
			observationDeclaredNull := false
			for _, metric := range metrics {
				if metric.GetName() == string(sparkplug.MetricJobLifecycleObservation) {
					observationDeclaredNull = metric.GetIsNull()
				}
			}
			require.True(t, observationDeclaredNull, "birth must carry no previous transition")
			d.abandonLifecycleLocked()
			observe(t, d, completed, now.Add(13*time.Second), "")
		})
	}

	t.Run("transport rebirth cannot finish a previous trace", func(t *testing.T) {
		d := newFixture()
		d.armLifecycleLocked(command, baseline, 1, now, 5*time.Second)
		observe(t, d, printing, now.Add(time.Second), sparkplug.JobLifecycleStarted)
		d.abandonLifecycleLocked()
		observe(t, d, completed, now.Add(2*time.Second), "")
		require.Nil(t, d.values[sparkplug.MetricJobLifecycleObservation])
	})
	t.Run("already seen same file", func(t *testing.T) {
		d := newFixture()
		d.armLifecycleLocked(command, timedJobSample{observation: completed, at: now}, 1, now, 5*time.Second)
		require.Nil(t, d.job.lifecycle)
		observe(t, d, printing, now.Add(time.Second), "")
	})
	t.Run("stale or future baseline cannot bind the attempt", func(t *testing.T) {
		for _, offset := range []time.Duration{-10 * time.Second, time.Second} {
			d := newFixture()
			d.armLifecycleLocked(command, timedJobSample{observation: idle, at: now.Add(offset)}, 1, now, 5*time.Second)
			require.Nil(t, d.job.lifecycle)
		}
	})
	t.Run("terminal or paused first sample has no proven start", func(t *testing.T) {
		for _, sample := range []*adapters.PrinterJobObservation{completed, paused} {
			d := newFixture()
			d.armLifecycleLocked(command, baseline, 1, now, 5*time.Second)
			observe(t, d, sample, now.Add(time.Second), "")
			observe(t, d, printing, now.Add(2*time.Second), "")
		}
	})
}

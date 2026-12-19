package db

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/madfam-org/pravara-mes/apps/telemetry-worker/internal/command"
	"github.com/madfam-org/pravara-mes/packages/sparkplug"
	"github.com/madfam-org/pravara-mes/packages/sparkplug/host"
)

const (
	EventMachineJobLifecycleObserved = "machine.job_lifecycle_observed"
	lifecycleClockBasis              = "edge_monotonic_observation"
	maxLifecycleBytes                = 1024
	maxLifecycleSequence             = 1<<53 - 1
)

var (
	lifecycleArtifactSHA = regexp.MustCompile(`^[0-9a-f]{64}$`)
	lifecycleElapsedNS   = regexp.MustCompile(`^(0|[1-9][0-9]{0,18})$`)
	lifecycleInstant     = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`)
)

type machineJobLifecycleData struct {
	sparkplug.JobLifecycleObservation
	MachineID        uuid.UUID  `json:"machine_id"`
	DispatchID       *uuid.UUID `json:"dispatch_id"`
	TaskID           *uuid.UUID `json:"task_id"`
	BrokerReceivedAt time.Time  `json:"broker_received_at"`
	ClockBasis       string     `json:"clock_basis"`
}

// decodeLifecycleObservation accepts one closed JSON object. Checking keys as
// they arrive rejects aliases, repeated keys and trailing values.
func decodeLifecycleObservation(raw string) (sparkplug.JobLifecycleObservation, error) {
	var obs sparkplug.JobLifecycleObservation
	if len(raw) == 0 || len(raw) > maxLifecycleBytes {
		return obs, errors.New("lifecycle payload length outside limits")
	}
	fields := map[string]any{
		"command_id": &obs.CommandID, "job_id": &obs.JobID, "observer_id": &obs.ObserverID,
		"artifact_sha256": &obs.ArtifactSHA256, "sequence": &obs.Sequence, "phase": &obs.Phase,
		"elapsed_ns": &obs.ElapsedNS, "observed_at": &obs.ObservedAt,
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	if open, err := dec.Token(); err != nil || open != json.Delim('{') {
		return obs, errors.New("lifecycle payload must be an object")
	}
	for dec.More() {
		token, err := dec.Token()
		key, isString := token.(string)
		target, known := fields[key]
		if err != nil || !isString || !known {
			return obs, errors.New("invalid or repeated lifecycle field")
		}
		if err := dec.Decode(target); err != nil {
			return obs, errors.New("invalid lifecycle field type")
		}
		delete(fields, key)
	}
	if closeToken, err := dec.Token(); err != nil || closeToken != json.Delim('}') || len(fields) != 0 {
		return obs, errors.New("incomplete lifecycle payload")
	}
	if _, err := dec.Token(); err != io.EOF {
		return obs, errors.New("trailing lifecycle payload")
	}

	for _, id := range []string{obs.CommandID, obs.JobID, obs.ObserverID} {
		parsed, err := uuid.Parse(id)
		if err != nil || parsed == uuid.Nil || parsed.String() != id {
			return obs, errors.New("lifecycle identifier is not a canonical UUID")
		}
	}
	if !lifecycleArtifactSHA.MatchString(obs.ArtifactSHA256) {
		return obs, errors.New("invalid lifecycle artifact digest")
	}
	if obs.Sequence < 1 || obs.Sequence > maxLifecycleSequence {
		return obs, errors.New("lifecycle sequence outside limits")
	}
	switch obs.Phase {
	case sparkplug.JobLifecycleStarted, sparkplug.JobLifecyclePaused, sparkplug.JobLifecycleResumed,
		sparkplug.JobLifecycleCompleted, sparkplug.JobLifecycleFailed, sparkplug.JobLifecycleCancelled, sparkplug.JobLifecycleInterrupted:
	default:
		return obs, errors.New("unknown lifecycle phase")
	}
	if !lifecycleElapsedNS.MatchString(obs.ElapsedNS) {
		return obs, errors.New("invalid lifecycle elapsed nanoseconds")
	}
	if _, err := strconv.ParseInt(obs.ElapsedNS, 10, 64); err != nil {
		return obs, errors.New("lifecycle elapsed nanoseconds outside limits")
	}
	if (obs.Sequence == 1) != (obs.Phase == sparkplug.JobLifecycleStarted) || (obs.Phase == "started" && obs.ElapsedNS != "0") {
		return obs, errors.New("invalid first lifecycle observation")
	}
	timestamp, err := time.Parse(time.RFC3339Nano, obs.ObservedAt)
	if err != nil || timestamp.Year() < 1 || !lifecycleInstant.MatchString(obs.ObservedAt) {
		return obs, errors.New("lifecycle observation requires an RFC3339 UTC timestamp")
	}
	obs.ObservedAt = timestamp.Format(time.RFC3339Nano)
	return obs, nil
}

// captureJobLifecycle records optional, independent DDATA evidence. Ordinary
// snapshot and command-ack handling do not depend on the optional evidence.
func (s *SparkplugStore) captureJobLifecycle(ctx context.Context, tx *sql.Tx, machine command.AckMachine, r host.DeviceReport) error {
	raw, present := r.Values[sparkplug.MetricJobLifecycleObservation]
	if r.Birth || !present {
		return nil
	}
	report, isString := raw.(string)
	if !isString {
		s.log.WithField("machine_id", machine.ID).Warn("Sparkplug lifecycle observation requires a string")
		return nil
	}
	obs, err := decodeLifecycleObservation(report)
	if err != nil {
		s.log.WithField("machine_id", machine.ID).WithError(err).Warn("Sparkplug lifecycle observation skipped")
		return nil
	}
	if jobID, ok := r.Values[sparkplug.MetricJobID].(string); !ok || jobID != obs.JobID || r.ReceivedAt.IsZero() {
		s.log.WithField("machine_id", machine.ID).Warn("Sparkplug lifecycle observation lacks the same-packet Job/Id or broker receipt")
		return nil
	}

	var task, dispatch uuid.NullUUID
	err = tx.QueryRowContext(ctx, `
		SELECT c.task_id, d.id
		FROM task_commands c
		LEFT JOIN dispatch_jobs d ON d.command_id = c.command_id
		  AND d.tenant_id = c.tenant_id AND d.machine_id = c.machine_id AND d.task_id = c.task_id
		WHERE c.tenant_id = $1 AND c.machine_id = $2 AND c.command_id = $3
		  AND c.command_type = 'start_job' AND c.issued_at IS NOT NULL
		  AND (c.sent_at IS NOT NULL OR c.acked_at IS NOT NULL)
		  AND COALESCE(c.task_id, c.command_id) = $4
		  AND jsonb_typeof(c.parameters -> $5::text) = 'string' AND c.parameters ->> $5::text = $6`,
		machine.TenantID, machine.ID, obs.CommandID, obs.JobID, command.ParamArtifactSHA256, obs.ArtifactSHA256,
	).Scan(&task, &dispatch)
	if errors.Is(err, sql.ErrNoRows) {
		s.log.WithField("machine_id", machine.ID).Warn("Sparkplug lifecycle observation did not match an issued start command")
		return nil
	}
	if err != nil {
		return fmt.Errorf("bind lifecycle observation: %w", err)
	}

	// Packet receipt time and optional dispatch enrichment are intentionally
	// excluded from the identity. Exact observation replays keep the first
	// durable receipt; distinct valid facts sharing an ordinal remain visible.
	canonical, err := json.Marshal(obs)
	if err != nil {
		return fmt.Errorf("canonical lifecycle observation: %w", err)
	}
	packet := sha256.Sum256(canonical)
	identity := fmt.Sprintf("pravara.machine.job_lifecycle_observed.v1/%s/%x", machine.ID, packet)
	env := outboxEnvelope{
		ID: uuid.NewSHA1(machine.TenantID, []byte(identity)).String(), Type: EventMachineJobLifecycleObserved,
		TenantID: machine.TenantID, Timestamp: r.ReceivedAt.UTC(),
		Data: machineJobLifecycleData{
			JobLifecycleObservation: obs, MachineID: machine.ID, DispatchID: nullableUUID(dispatch),
			TaskID: nullableUUID(task), BrokerReceivedAt: r.ReceivedAt.UTC(), ClockBasis: lifecycleClockBasis,
		},
	}
	return storeOutboxEvent(ctx, tx, NamespaceMachines, env, true)
}

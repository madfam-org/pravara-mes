package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"

	"github.com/madfam-org/pravara-mes/packages/sparkplug"
	"github.com/madfam-org/pravara-mes/packages/sparkplug/host"
	pb "github.com/madfam-org/pravara-mes/packages/sparkplug/sparkplugpb"
)

const testLifecycleDigest = "3e99adb38a3a64929219dbeac621c9551b73018691de53c84005355b9eff7d2e"

func testLifecycleObservation() sparkplug.JobLifecycleObservation {
	return sparkplug.JobLifecycleObservation{
		CommandID:      "00000000-0000-4000-8000-0000000000d1",
		JobID:          "00000000-0000-4000-8000-0000000000d2",
		ObserverID:     "00000000-0000-4000-8000-0000000000d3",
		ArtifactSHA256: testLifecycleDigest, Sequence: 1, Phase: sparkplug.JobLifecycleStarted,
		ElapsedNS: "0", ObservedAt: "2026-12-08T03:05:00.123456789Z",
	}
}

func encodeLifecycle(t *testing.T, obs sparkplug.JobLifecycleObservation) string {
	t.Helper()
	raw, err := json.Marshal(obs)
	require.NoError(t, err)
	return string(raw)
}

func TestDecodeLifecycleObservationClosedWireFormat(t *testing.T) {
	obs := testLifecycleObservation()
	valid := encodeLifecycle(t, obs)
	decoded, err := decodeLifecycleObservation(valid)
	require.NoError(t, err)
	require.Equal(t, obs, decoded)
	cases := map[string]string{
		"extra object":            valid + "{}",
		"repeated key":            strings.Replace(valid, `"sequence":1`, `"sequence":1,"sequence":1`, 1),
		"unknown case alias":      strings.Replace(valid, `"sequence"`, `"Sequence"`, 1),
		"unknown key":             strings.Replace(valid, `"sequence"`, `"event_number"`, 1),
		"null integer":            strings.Replace(valid, `"sequence":1`, `"sequence":null`, 1),
		"decimal integer":         strings.Replace(valid, `"sequence":1`, `"sequence":1.0`, 1),
		"invalid origin sequence": strings.Replace(valid, `"sequence":1`, `"sequence":2`, 1),
		"nil id":                  strings.Replace(valid, obs.ObserverID, uuid.Nil.String(), 1),
		"unknown time offset":     strings.Replace(valid, "789Z", "789-00:00", 1),
		"overprecision":           strings.Replace(valid, "789Z", "7890Z", 1),
		"unsupported year":        strings.Replace(valid, "2026-12-08", "0000-12-08", 1),
		"noncanonical elapsed":    strings.Replace(valid, `"elapsed_ns":"0"`, `"elapsed_ns":"00"`, 1),
		"elapsed overflow":        strings.Replace(valid, `"elapsed_ns":"0"`, `"elapsed_ns":"9223372036854775808"`, 1),
		"invalid start elapsed":   strings.Replace(valid, `"elapsed_ns":"0"`, `"elapsed_ns":"1"`, 1),
		"unknown phase":           strings.Replace(valid, "started", "observed", 1),
		"oversize":                valid + strings.Repeat(" ", maxLifecycleBytes),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := decodeLifecycleObservation(raw)
			require.Error(t, err)
		})
	}
}

func newLifecycleTestStore(pool *sql.DB) *SparkplugStore {
	log := logrus.New()
	log.SetOutput(io.Discard)
	return NewSparkplugStore(newStoreWithDB(pool), NewCommandLedgerWithScope(pool, TxTenantScope{DB: pool}), log)
}

func lifecyclePGReport(t *testing.T, store *SparkplugStore, edge *host.EdgeNode, device string, birth bool, at time.Time, values map[sparkplug.MetricName]any) {
	t.Helper()
	out, err := store.DeviceReport(context.Background(), *edge, host.DeviceReport{
		DeviceID: device, Birth: birth, BdSeq: 4, Seq: 1, Timestamp: at, ReceivedAt: at, Values: values,
	})
	require.NoError(t, err)
	require.True(t, out.Registered)
}

const queryLifecycleCount = "SELECT count(*)::text FROM event_outbox WHERE event_type = 'machine.job_lifecycle_observed'"

func TestSparkplugLifecyclePG_HistoryReplayAndIsolation(t *testing.T) {
	pool := spAppDB(t)
	store := newLifecycleTestStore(pool)
	a, b := spNewTenant(t, pool), spNewTenant(t, pool)
	spEdgeNode(t, pool, a, "plant", false)
	spEdgeNode(t, pool, b, "plant", false)
	machine := spMachine(t, pool, a, "VORON-01", "plant")
	spMachine(t, pool, a, "OTHER-01", "plant")
	spMachine(t, pool, b, "VORON-01", "plant")
	edgeA, err := store.ResolveEdgeNode(context.Background(), a.slug, "plant")
	require.NoError(t, err)
	edgeB, err := store.ResolveEdgeNode(context.Background(), b.slug, "plant")
	require.NoError(t, err)
	task := uuid.New()
	dispatch := uuid.New()
	spExec(t, pool, a.id, `INSERT INTO tasks (id, tenant_id, machine_id, title, status) VALUES ($1,$2,$3,'Fixture task','in_progress')`,
		task, a.id, machine)
	params := `{"artifact_sha256":"` + testLifecycleDigest + `"}`
	cmd := spCommand(t, pool, a, machine, &task, "start_job", "acknowledged", params)
	spExec(t, pool, a.id, `INSERT INTO dispatch_jobs (id, tenant_id, machine_id, task_id, command_id) VALUES ($1,$2,$3,$4,$5)`,
		dispatch, a.id, machine, task, cmd)
	unsent := spCommand(t, pool, a, machine, &task, "start_job", "pending", params)
	spExec(t, pool, a.id, `UPDATE task_commands SET sent_at = NULL WHERE command_id = $1`, unsent)
	pause := spCommand(t, pool, a, machine, &task, "pause", "sent", params)
	obs := testLifecycleObservation()
	obs.CommandID, obs.JobID = cmd.String(), task.String()
	at := time.Date(2026, 12, 8, 3, 5, 1, 345678901, time.UTC)

	values := func(job any, metric any) map[sparkplug.MetricName]any {
		return map[sparkplug.MetricName]any{
			sparkplug.MetricJobID:                   job,
			sparkplug.MetricJobLifecycleObservation: metric,
			sparkplug.MetricStateProgress:           51.5,
		}
	}
	send := func(ref *host.EdgeNode, device string, birth bool, received time.Time, metrics map[sparkplug.MetricName]any) {
		t.Helper()
		lifecyclePGReport(t, store, ref, device, birth, received, metrics)
	}
	raw := encodeLifecycle(t, obs)
	send(edgeA, "VORON-01", true, at, values(obs.JobID, raw))
	send(edgeA, "VORON-01", false, at, values(nil, raw))
	send(edgeA, "VORON-01", false, at, values(obs.JobID, "not JSON"))
	send(edgeA, "OTHER-01", false, at, values(obs.JobID, raw))
	send(edgeB, "VORON-01", false, at, values(obs.JobID, raw))
	bad := obs
	bad.ArtifactSHA256 = strings.Repeat("a", 64)
	send(edgeA, "VORON-01", false, at, values(obs.JobID, encodeLifecycle(t, bad)))
	bad = obs
	bad.JobID = obs.CommandID // A task-backed command must use its task ID.
	send(edgeA, "VORON-01", false, at, values(bad.JobID, encodeLifecycle(t, bad)))
	bad = obs
	bad.CommandID = unsent.String()
	send(edgeA, "VORON-01", false, at, values(obs.JobID, encodeLifecycle(t, bad)))
	bad.CommandID = pause.String()
	send(edgeA, "VORON-01", false, at, values(obs.JobID, encodeLifecycle(t, bad)))
	require.Equal(t, "0", spScalar(t, pool, a.id, queryLifecycleCount))
	require.Equal(t, "0", spScalar(t, pool, b.id, queryLifecycleCount))
	require.Equal(t, "51.5", spScalar(t, pool, a.id, `SELECT progress::text FROM machine_live_state WHERE machine_id = $1`, machine))

	send(edgeA, "VORON-01", false, at, values(obs.JobID, raw))
	send(edgeA, "VORON-01", false, at.Add(time.Second), values(obs.JobID, raw+"\n"))
	conflict := obs
	conflict.ObservedAt = "2026-12-08T03:05:00.123456790Z"
	send(edgeA, "VORON-01", false, at.Add(2*time.Second), values(obs.JobID, encodeLifecycle(t, conflict)))
	require.Equal(t, "2", spScalar(t, pool, a.id, queryLifecycleCount))
	require.Equal(t, "0", spScalar(t, pool, b.id, queryLifecycleCount))
	require.Equal(t, "0", spScalar(t, pool, a.id, queryLifecycleCount+" AND NOT delivered"))
	require.Equal(t, "2", spScalar(t, pool, a.id, queryLifecycleCount+" AND payload->'data'->>'observer_id' = $1 AND payload->'data'->>'sequence' = '1'", obs.ObserverID))
	require.Equal(t, at.Format(time.RFC3339Nano), spScalar(t, pool, a.id, `SELECT payload->'data'->>'broker_received_at'
		FROM event_outbox WHERE event_type = $1 AND payload->'data'->>'observed_at' = $2`, EventMachineJobLifecycleObserved, obs.ObservedAt))
	require.Equal(t, dispatch.String(), spScalar(t, pool, a.id, `SELECT payload->'data'->>'dispatch_id'
		FROM event_outbox WHERE event_type = $1 AND payload->'data'->>'observed_at' = $2`, EventMachineJobLifecycleObserved, obs.ObservedAt))
	require.Equal(t, "acknowledged", spScalar(t, pool, a.id, `SELECT status FROM task_commands WHERE command_id = $1`, cmd))
}

func TestSparkplugLifecyclePG_UsesCommandIDWithoutTask(t *testing.T) {
	pool := spAppDB(t)
	store := newLifecycleTestStore(pool)
	tenant := spNewTenant(t, pool)
	spEdgeNode(t, pool, tenant, "plant", false)
	machine := spMachine(t, pool, tenant, "VORON-01", "plant")
	edge, err := store.ResolveEdgeNode(context.Background(), tenant.slug, "plant")
	require.NoError(t, err)
	params := `{"artifact_sha256":"` + testLifecycleDigest + `"}`
	commandID := spCommand(t, pool, tenant, machine, nil, "start_job", "completed", params)

	// A dispatch with the right command and machine must still match the task.
	unrelatedTask := uuid.New()
	spExec(t, pool, tenant.id, `INSERT INTO tasks (id, tenant_id, machine_id, title, status)
		VALUES ($1,$2,$3,'Different task','in_progress')`, unrelatedTask, tenant.id, machine)
	spExec(t, pool, tenant.id, `INSERT INTO dispatch_jobs (tenant_id, machine_id, task_id, command_id)
		VALUES ($1,$2,$3,$4)`, tenant.id, machine, unrelatedTask, commandID)
	obs := testLifecycleObservation()
	obs.CommandID, obs.JobID = commandID.String(), commandID.String()
	lifecyclePGReport(t, store, edge, "VORON-01", false, time.Now().UTC(), map[sparkplug.MetricName]any{
		sparkplug.MetricJobID: obs.JobID, sparkplug.MetricJobLifecycleObservation: encodeLifecycle(t, obs),
	})
	require.Equal(t, "1", spScalar(t, pool, tenant.id, queryLifecycleCount+
		" AND payload->'data'->'task_id' = 'null'::jsonb AND payload->'data'->'dispatch_id' = 'null'::jsonb"))
}

func TestSparkplugLifecyclePG_ExportReplay(t *testing.T) {
	pool := spAppDB(t)
	store := newLifecycleTestStore(pool)
	tenant := spNewTenant(t, pool)
	const edgeID, device = "plant", "VORON-01"
	spEdgeNode(t, pool, tenant, edgeID, false)
	machine := uuid.MustParse("00000000-0000-4000-8000-000000000004")
	dispatch := uuid.MustParse("00000000-0000-4000-8000-000000000008")
	spExec(t, pool, tenant.id, `INSERT INTO machines (id, tenant_id, name, code, type, status, sparkplug_edge_id)
		VALUES ($1, $2, 'Synthetic evidence machine', $3, '3d_printer', 'offline', $4)`, machine, tenant.id, device, edgeID)

	wires := replayLifecycleWires(t)
	first, err := decodeLifecycleObservation(wires[0])
	require.NoError(t, err)
	taskID := uuid.MustParse(first.JobID)
	commandID := uuid.MustParse(first.CommandID)
	require.NotEqual(t, commandID, taskID, "export uses a task-backed synthetic start")
	spExec(t, pool, tenant.id, `INSERT INTO tasks (id, tenant_id, machine_id, title, status) VALUES ($1,$2,$3,'Replay fixture','in_progress')`,
		taskID, tenant.id, machine)
	spExec(t, pool, tenant.id, `INSERT INTO task_commands
		(tenant_id, task_id, machine_id, command_id, command_type, status, parameters, sent_at)
		VALUES ($1,$2,$3,$4,'start_job','acknowledged',jsonb_build_object('artifact_sha256',$5::text), now())`,
		tenant.id, taskID, machine, commandID, first.ArtifactSHA256)
	spExec(t, pool, tenant.id, `INSERT INTO dispatch_jobs (id, tenant_id, machine_id, task_id, command_id) VALUES ($1,$2,$3,$4,$5)`,
		dispatch, tenant.id, machine, taskID, commandID)

	engine := host.New(host.Options{Store: store, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	aliases := sparkplug.NewAliasTable()
	at, err := time.Parse(time.RFC3339Nano, first.ObservedAt)
	require.NoError(t, err)
	handle := func(kind sparkplug.MessageType, dev string, p *pb.Payload, err error) {
		t.Helper()
		require.NoError(t, err)
		data, err := sparkplug.Encode(p)
		require.NoError(t, err)
		engine.HandleMessage(context.Background(), sparkplug.Topic{
			GroupID: tenant.slug, Type: kind, EdgeNodeID: edgeID, DeviceID: dev,
		}.String(), data, at)
	}
	metric := func(name sparkplug.MetricName, value any) *pb.Payload_Metric {
		t.Helper()
		metric, err := sparkplug.NewContractMetric(name, value, at)
		require.NoError(t, err)
		return metric
	}
	nb, err := sparkplug.NodeBirth(4, 0, at, aliases)
	handle(sparkplug.NBIRTH, "", nb, err)
	db, err := sparkplug.DeviceBirth(device, 1, at, aliases, []*pb.Payload_Metric{
		metric(sparkplug.MetricJobID, nil), metric(sparkplug.MetricJobLifecycleObservation, nil),
	})
	handle(sparkplug.DBIRTH, device, db, err)
	for i, wire := range wires {
		obs, err := decodeLifecycleObservation(wire)
		require.NoError(t, err)
		require.Equal(t, first.CommandID, obs.CommandID)
		require.Equal(t, first.JobID, obs.JobID)
		require.Equal(t, first.ArtifactSHA256, obs.ArtifactSHA256)
		observed, err := time.Parse(time.RFC3339Nano, obs.ObservedAt)
		require.NoError(t, err)
		at = observed.Add(5 * time.Millisecond)
		data, err := sparkplug.DeviceData(device, uint64(i+2), at, aliases, []*pb.Payload_Metric{
			metric(sparkplug.MetricJobID, obs.JobID), metric(sparkplug.MetricJobLifecycleObservation, wire),
		})
		handle(sparkplug.DDATA, device, data, err)
	}

	var rows []json.RawMessage
	require.NoError(t, inTenantTx(context.Background(), pool, tenant.id, func(tx *sql.Tx) error {
		records, err := tx.Query(`SELECT row_to_json(e) FROM (
			SELECT id, tenant_id, event_type, channel_namespace, payload, delivered, created_at
			FROM event_outbox WHERE event_type = $1 ORDER BY (payload->'data'->>'sequence')::integer
		) e`, EventMachineJobLifecycleObserved)
		if err != nil {
			return err
		}
		defer records.Close()
		for records.Next() {
			var raw json.RawMessage
			if err := records.Scan(&raw); err != nil {
				return err
			}
			rows = append(rows, raw)
		}
		return records.Err()
	}))
	require.Len(t, rows, len(wires))
	for i, wire := range wires {
		var row struct {
			Delivered bool `json:"delivered"`
			Payload   struct {
				Type string                  `json:"type"`
				Data machineJobLifecycleData `json:"data"`
			} `json:"payload"`
		}
		require.NoError(t, json.Unmarshal(rows[i], &row))
		require.True(t, row.Delivered)
		require.Equal(t, EventMachineJobLifecycleObserved, row.Payload.Type)
		obs, err := decodeLifecycleObservation(wire)
		require.NoError(t, err)
		require.Equal(t, obs, row.Payload.Data.JobLifecycleObservation)
		require.Equal(t, &dispatch, row.Payload.Data.DispatchID)
		require.Equal(t, lifecycleClockBasis, row.Payload.Data.ClockBasis)
	}

	if out := os.Getenv("PRAVARA_LIFECYCLE_EXPORT_PATH"); out != "" {
		require.NoError(t, os.MkdirAll(filepath.Dir(out), 0o700))
		export, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		require.NoError(t, err)
		writer := json.NewEncoder(export)
		writer.SetIndent("", "  ")
		require.NoError(t, writer.Encode(map[string]any{
			"events": rows, "total": len(rows), "limit": 50, "offset": 0,
		}))
		require.NoError(t, export.Close())
	}
}

func replayLifecycleWires(t *testing.T) []string {
	t.Helper()
	if file := os.Getenv("PRAVARA_LIFECYCLE_WIRE_PATH"); file != "" {
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		var wires []string
		require.NoError(t, json.Unmarshal(data, &wires))
		require.Len(t, wires, 4)
		return wires
	}
	obs := testLifecycleObservation()
	return []string{
		encodeLifecycle(t, obs),
		encodeLifecycle(t, advanceLifecycle(obs, 2, sparkplug.JobLifecyclePaused, "3000000000", "2026-12-08T03:05:03.123456789Z")),
		encodeLifecycle(t, advanceLifecycle(obs, 3, sparkplug.JobLifecycleResumed, "5000000000", "2026-12-08T03:05:05.123456789Z")),
		encodeLifecycle(t, advanceLifecycle(obs, 4, sparkplug.JobLifecycleCompleted, "10000000000", "2026-12-08T03:05:10.123456789Z")),
	}
}

func advanceLifecycle(o sparkplug.JobLifecycleObservation, seq uint64, phase sparkplug.JobLifecyclePhase, elapsed, observed string) sparkplug.JobLifecycleObservation {
	o.Sequence, o.Phase, o.ElapsedNS, o.ObservedAt = seq, phase, elapsed, observed
	return o
}

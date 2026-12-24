package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/madfam-org/pravara-mes/apps/pravara-api/internal/fabrication"
	"github.com/madfam-org/pravara-mes/apps/pravara-api/internal/middleware"
)

// Use the scratch PostgreSQL rig and the actual Janua and RLS middleware.
// The fixture inserts job evidence; it never dispatches or calls a printer.
func TestJobActualsAuthorizationAndClocks(t *testing.T) {
	r := newScopeRig(t)
	// Share synthetic identity with the downstream integration fixture.
	r.tenantID = uuid.MustParse("00000000-0000-4000-8000-000000000001")
	_, err := r.sqlDB.Exec(`INSERT INTO tenants (id, name, slug) VALUES ($1, 'Clock test tenant', 'clock-test')`, r.tenantID)
	require.NoError(t, err)
	read := r.machineToken(t, middleware.ScopeRead, nil)
	jobs := r.machineToken(t, middleware.ScopeJobs, nil)
	cogs := r.machineToken(t, middleware.ScopeCogsRead, nil)
	tenantB := uuid.New()
	_, err = r.sqlDB.Exec(`INSERT INTO tenants (id, name, slug) VALUES ($1, 'Other tenant', $2)`, tenantB, tenantB.String())
	require.NoError(t, err)
	other := r.machineToken(t, middleware.ScopeRead, func(claims jwt.MapClaims) { claims["tenant_id"] = tenantB.String() })

	sqlExec := func(t *testing.T, statement string, args ...any) {
		t.Helper()
		_, err := r.sqlDB.Exec(statement, args...)
		require.NoError(t, err)
	}
	get := func(t *testing.T, path, token string) JobActuals {
		t.Helper()
		w := r.do(http.MethodGet, path, token, nil)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
		var a JobActuals
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &a))
		return a
	}
	machine := uuid.MustParse("00000000-0000-4000-8000-000000000004")
	printer, job, task, dispatchID, command := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	sqlExec(t, `INSERT INTO machines (id, tenant_id, name, code) VALUES ($1, $2, 'Test printer', 'test-printer')`,
		machine, r.tenantID)
	sqlExec(t, `INSERT INTO printer_connections (id, tenant_id, machine_id, name, connection_type)
		VALUES ($1, $2, $3, 'Test printer connection', 'serial')`, printer, r.tenantID, machine)
	sqlExec(t, `INSERT INTO tasks (id, tenant_id, machine_id, title) VALUES ($1, $2, $3, 'Test task')`, task, r.tenantID, machine)
	sqlExec(t, `INSERT INTO print_jobs (id, tenant_id, connection_id, task_id, job_name, status, started_at, paused_at,
		actual_time_seconds, estimated_time_seconds, time_elapsed_seconds, updated_at)
		VALUES ($1, $2, $3, $4, 'Test print', 'paused', '2026-12-07T21:05:00-06:00',
		'2026-12-07T21:30:00-06:00', 123, 500, 600, '2026-12-08T03:30:05Z')`, job, r.tenantID, printer, task)
	sqlExec(t, `INSERT INTO dispatch_jobs (id, tenant_id, task_id, machine_id, command_id, status)
		VALUES ($1, $2, $3, $4, $5, 'command_enqueued')`, dispatchID, r.tenantID, task, machine, command)

	printPath := "/v1/jobs/print_job/" + job.String() + "/actuals"
	dispatchPath := "/v1/jobs/dispatch/" + dispatchID.String() + "/actuals"
	for _, path := range []string{printPath, dispatchPath} {
		assert.Equal(t, http.StatusUnauthorized, r.do(http.MethodGet, path, "", nil).Code)
		assert.Equal(t, http.StatusForbidden, r.do(http.MethodGet, path, cogs, nil).Code)
		assert.Equal(t, http.StatusNotFound, r.do(http.MethodGet, path+"?tenantId="+r.tenantID.String(), other, nil).Code)
	}
	assert.Equal(t, http.StatusBadRequest, r.do(http.MethodGet, "/v1/jobs/task/"+task.String()+"/actuals", read, nil).Code)
	assert.Equal(t, http.StatusBadRequest, r.do(http.MethodGet, "/v1/jobs/print_job/invalid/actuals", read, nil).Code)
	assert.Equal(t, http.StatusNotFound, r.do(http.MethodGet, "/v1/jobs/dispatch/"+job.String()+"/actuals", read, nil).Code)

	t.Run("print record and raw reported time", func(t *testing.T) {
		want := `{"tenantId":"` + r.tenantID.String() + `","id":"` + job.String() + `","kind":"print_job",
			"machineId":"` + machine.String() + `","status":"paused","startedAt":"2026-12-08T03:05:00Z","endedAt":null,
			"reportedRunSeconds":123,"clockBasis":"print_job_record","updatedAt":"2026-12-08T03:30:05Z"}`
		w := r.do(http.MethodGet, printPath, read, nil)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.JSONEq(t, want, w.Body.String())
		t.Logf("print actuals fixture %s", w.Body.Bytes())
		assert.Equal(t, "paused", get(t, printPath, jobs).Status)
		assert.Equal(t, "paused", get(t, printPath, r.userToken(t)).Status)

		sqlExec(t, `UPDATE print_jobs SET status = 'failed', failed_at = '2026-12-08T03:50:00Z',
			completed_at = '2026-12-08T03:51:00Z', actual_time_seconds = NULL WHERE id = $1`, job)
		a := get(t, printPath, read)
		assert.Equal(t, "failed", a.Status)
		require.NotNil(t, a.EndedAt)
		assert.Equal(t, "2026-12-08T03:50:00Z", a.EndedAt.Format(time.RFC3339))
		assert.Nil(t, a.MachineID, "the current printer connection cannot establish historical machine identity")
		assert.Nil(t, a.ReportedRunSeconds, "neither elapsed time, estimates, nor a subtraction become a report")

		sqlExec(t, `UPDATE print_jobs SET status = 'paused', connection_id = NULL WHERE id = $1`, job)
		assert.Nil(t, get(t, printPath, read).MachineID, "a task assignment cannot substitute for the connection")
	})

	t.Run("dispatch requires a verified completion receipt", func(t *testing.T) {
		a := get(t, dispatchPath, read)
		assert.Equal(t, "unknown", a.Status, "command enqueue does not establish a physical start")
		assert.Nil(t, a.StartedAt)
		assert.Nil(t, a.EndedAt)
		assert.Nil(t, a.ReportedRunSeconds)
		sqlExec(t, `UPDATE dispatch_jobs SET status = 'completed', completed_at = '2026-12-08T03:40:05Z',
			updated_at = '2026-12-08T03:40:05Z' WHERE id = $1`, dispatchID)
		a = get(t, dispatchPath, read)
		assert.Equal(t, "completed", a.Status)
		assert.Nil(t, a.EndedAt, "runner completion time does not establish physical completion")

		fromPrinter := time.Date(2026, 12, 8, 3, 40, 0, 100e6, time.UTC)
		received := fromPrinter.Add(400 * time.Millisecond)
		recorded := received.Add(50 * time.Millisecond)
		receiptID := uuid.New()
		encodedTask, err := json.Marshal(map[string]any{"data": map[string]any{
			"machine_id": machine, "task_id": task, "command_id": command, "status": "completed", "command_type": "start_job",
		}})
		require.NoError(t, err)
		encodedMachine, err := json.Marshal(map[string]any{"data": map[string]any{
			"machine_id": machine, "task_id": task, "command_id": command, "job_id": task, "job_status": "complete",
			"printer_reported_at": fromPrinter, "host_received_at": received,
		}})
		require.NoError(t, err)
		insertReceipt := func(id uuid.UUID, kind, namespace string, payload []byte) {
			sqlExec(t, `INSERT INTO event_outbox (id, tenant_id, event_type, channel_namespace, payload, created_at)
				VALUES ($1, $2, $3, $4, $5, $6)`, id, r.tenantID, kind, namespace, payload, recorded)
		}
		insertReceipt(uuid.New(), "task.job_completed", "tasks", encodedTask)
		insertReceipt(receiptID, "machine.job_completed", "machines", encodedMachine)
		rec := fabrication.ManufacturingRecord{
			Format: fabrication.ManufacturingRecordFormat, FormatVersion: "1.0.0",
			DispatchID: dispatchID.String(), CommandID: command.String(), TaskID: task.String(), MachineID: machine.String(),
			PrinterReportedAt: &fromPrinter, BrokerReceivedAt: &received, ServerRecordedAt: recorded,
		}
		digest, raw, err := rec.Digest()
		require.NoError(t, err)
		sqlExec(t, `INSERT INTO manufacturing_records (tenant_id, dispatch_id, command_id, task_id, machine_id,
			instance_uuid, completion_event_id, record, record_sha256, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, '2026-12-08T03:40:06Z')`,
			r.tenantID, dispatchID, command, task, machine, uuid.New(), receiptID, raw, digest)
		a = get(t, dispatchPath, read)
		assert.Equal(t, "printer_reported", a.ClockBasis)
		require.NotNil(t, a.EndedAt)
		assert.True(t, fromPrinter.Equal(*a.EndedAt))
		w := r.do(http.MethodGet, dispatchPath, read, nil)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		t.Logf("dispatch actuals fixture %s", w.Body.Bytes())
		assert.Equal(t, "2026-12-08T03:40:06Z", a.UpdatedAt.Format(time.RFC3339))
		assert.Nil(t, a.StartedAt)
		assert.Nil(t, a.ReportedRunSeconds)

		insertReceipt(uuid.New(), "machine.job_completed", "machines", encodedMachine)
		a = get(t, dispatchPath, read)
		assert.Equal(t, "unavailable", a.ClockBasis)
		assert.Nil(t, a.EndedAt, "two competing machine receipts cannot provide a clock")
	})
}

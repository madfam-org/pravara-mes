package repositories

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// PrintJobClock is the stored print job clock and its registered printer
// connection. It never substitutes a task assignment or slicer estimate.
type PrintJobClock struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	MachineID       *uuid.UUID
	Status          string
	ReportedSeconds *int64
	StartedAt       *time.Time
	CompletedAt     *time.Time
	FailedAt        *time.Time
	CancelledAt     *time.Time
	UpdatedAt       time.Time
}

// PrintJobClock reads a clock from one tenant's print job (nil when absent),
// without reading printer connection credentials.
func (r *JobConsumptionRepository) PrintJobClock(ctx context.Context, id uuid.UUID) (*PrintJobClock, error) {
	p := &PrintJobClock{}
	var machine uuid.NullUUID
	var reported sql.NullInt64
	var started, completed, failed, cancelled sql.NullTime
	err := r.db.QueryRowContext(ctx, `
		SELECT pj.id, pj.tenant_id, m.id, pj.status, pj.actual_time_seconds,
		       pj.started_at, pj.completed_at, pj.failed_at, pj.cancelled_at,
		       COALESCE(pj.updated_at, pj.created_at, pj.queued_at)
		FROM print_jobs pj
		LEFT JOIN printer_connections pc ON pc.id = pj.connection_id AND pc.tenant_id = pj.tenant_id
		LEFT JOIN machines m ON m.id = pc.machine_id AND m.tenant_id = pj.tenant_id
		WHERE pj.id = $1 AND `+tenantMatchOn("pj"), id).
		Scan(&p.ID, &p.TenantID, &machine, &p.Status, &reported,
			&started, &completed, &failed, &cancelled, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load print job clock: %w", err)
	}
	p.MachineID = ptrUUID(machine)
	if reported.Valid && reported.Int64 >= 0 {
		p.ReportedSeconds = &reported.Int64
	}
	p.StartedAt, p.CompletedAt, p.FailedAt, p.CancelledAt = clockTime(started), clockTime(completed), clockTime(failed), clockTime(cancelled)
	return p, nil
}

func clockTime(t sql.NullTime) *time.Time {
	if !t.Valid || t.Time.IsZero() {
		return nil
	}
	utc := t.Time.UTC()
	return &utc
}

// UniqueCompletionReceipt returns a dispatch's pinned, highest-priority
// receipt only when its receipt class has exactly one row for the command.
// A machine and a task receipt can be legitimate companions. Two receipts in
// the preferred class are ambiguous even if one was selected by the runner.
func (s *DispatchSources) UniqueCompletionReceipt(ctx context.Context, types []string, commandID, receiptID uuid.UUID) (*CompletionEvent, error) {
	var ev CompletionEvent
	var payload []byte
	var count int64
	err := s.db.QueryRowContext(ctx, `
		SELECT id, event_type, created_at, payload, count(*) OVER (PARTITION BY event_type)
		FROM event_outbox
		WHERE event_type = ANY($1) AND payload -> 'data' ->> 'command_id' = $2 AND `+tenantMatch+`
		ORDER BY array_position($1::text[], event_type::text), created_at LIMIT 1`,
		pq.Array(types), commandID.String()).Scan(&ev.EventID, &ev.Type, &ev.CreatedAt, &payload, &count)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load dispatch completion receipt: %w", err)
	}
	if count != 1 || ev.EventID != receiptID {
		return nil, nil
	}
	var env struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(payload, &env); err != nil {
		return nil, fmt.Errorf("decode dispatch completion receipt: %w", err)
	}
	ev.Data = env.Data
	return &ev, nil
}

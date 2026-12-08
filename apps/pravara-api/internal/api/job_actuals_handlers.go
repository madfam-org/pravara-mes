package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"

	"github.com/madfam-org/pravara-mes/apps/pravara-api/internal/db/repositories"
	"github.com/madfam-org/pravara-mes/apps/pravara-api/internal/dispatch"
	"github.com/madfam-org/pravara-mes/apps/pravara-api/internal/fabrication"
	"github.com/madfam-org/pravara-mes/apps/pravara-api/internal/middleware"
)

// JobActuals is a snapshot of the clock evidence recorded by Pravara.
type JobActuals struct {
	TenantID           uuid.UUID  `json:"tenantId"`
	ID                 uuid.UUID  `json:"id"`
	Kind               string     `json:"kind"`
	MachineID          *uuid.UUID `json:"machineId"`
	Status             string     `json:"status"`
	StartedAt          *time.Time `json:"startedAt"`
	EndedAt            *time.Time `json:"endedAt"`
	ReportedRunSeconds *int64     `json:"reportedRunSeconds"`
	ClockBasis         string     `json:"clockBasis"`
	UpdatedAt          time.Time  `json:"updatedAt"`
}

type jobActualsHandler struct {
	prints    *repositories.JobConsumptionRepository
	dispatch  *repositories.DispatchRepository
	passports *repositories.PassportRepository
	sources   *repositories.DispatchSources
	log       *logrus.Logger
}

func (h *jobActualsHandler) get(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	rawTenant, _ := middleware.GetTenantID(c)
	tenantID, err := uuid.Parse(rawTenant)
	if err != nil || tenantID == uuid.Nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden", "message": "no tenant context"})
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || id == uuid.Nil {
		badRequest(c, "invalid_id", "id must be a non-zero UUID")
		return
	}

	var actuals *JobActuals
	switch c.Param("kind") {
	case repositories.JobKindPrintJob:
		actuals, err = h.printActuals(c, id)
	case repositories.JobKindDispatch:
		actuals, err = h.dispatchActuals(c, id)
	default:
		badRequest(c, "invalid_kind", "kind must be print_job or dispatch")
		return
	}
	switch {
	case err != nil:
		h.log.WithError(err).WithField("job_id", id).Error("Job clock lookup failed")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error", "message": "Job clock lookup failed"})
	case actuals == nil || actuals.TenantID != tenantID:
		c.JSON(http.StatusNotFound, gin.H{"error": "job_not_found", "message": "Job not found"})
	default:
		c.JSON(http.StatusOK, actuals)
	}
}

func (h *jobActualsHandler) printActuals(c *gin.Context, id uuid.UUID) (*JobActuals, error) {
	p, err := h.prints.PrintJobClock(c.Request.Context(), id)
	if err != nil || p == nil {
		return nil, err
	}
	a := &JobActuals{
		TenantID: p.TenantID, ID: p.ID, Kind: repositories.JobKindPrintJob,
		Status: "unknown", StartedAt: p.StartedAt, ReportedRunSeconds: p.ReportedSeconds,
		ClockBasis: "unavailable", UpdatedAt: p.UpdatedAt.UTC(),
	}
	// The live connection is a current association. The job carries no
	// immutable machine identity to expose for a finished print job.
	switch p.Status {
	case "pending", "preparing":
		a.Status, a.MachineID = "pending", p.MachineID
	case "printing":
		a.Status, a.MachineID = "running", p.MachineID
	case "paused":
		a.Status, a.MachineID = "paused", p.MachineID
	case "completed":
		a.Status, a.EndedAt = "completed", p.CompletedAt
	case "failed":
		a.Status, a.EndedAt = "failed", p.FailedAt
	case "cancelled":
		a.Status, a.EndedAt = "cancelled", p.CancelledAt
	}
	if a.EndedAt != nil && a.StartedAt != nil && a.EndedAt.Before(*a.StartedAt) {
		a.EndedAt = nil
	}
	if a.StartedAt != nil || a.EndedAt != nil || a.ReportedRunSeconds != nil {
		a.ClockBasis = "print_job_record"
	}
	return a, nil
}

func (h *jobActualsHandler) dispatchActuals(c *gin.Context, id uuid.UUID) (*JobActuals, error) {
	ctx := c.Request.Context()
	d, err := h.dispatch.Get(ctx, id)
	if err != nil || d == nil {
		return nil, err
	}
	a := &JobActuals{
		TenantID: d.TenantID, ID: d.ID, Kind: repositories.JobKindDispatch, MachineID: d.MachineID,
		Status: "unknown", ClockBasis: "unavailable", UpdatedAt: d.UpdatedAt.UTC(),
	}
	switch d.Status {
	case repositories.DispatchQueued, repositories.DispatchReserved, repositories.DispatchRendered,
		repositories.DispatchSlicing, repositories.DispatchSliced:
		a.Status = "pending"
	case repositories.DispatchCompleted, repositories.DispatchFailed, repositories.DispatchCancelled:
		a.Status = d.Status
	}

	// Completion of the dispatch workflow is separate from the machine receipt.
	if a.Status != "completed" || d.CommandID == nil || d.MachineID == nil {
		return a, nil
	}
	row, err := h.passports.RecordByDispatch(ctx, id)
	if err != nil {
		return nil, err
	}
	if row == nil || row.TenantID != d.TenantID || row.DispatchID != d.ID || row.CommandID != *d.CommandID ||
		row.TaskID == nil || *row.TaskID != d.TaskID || row.MachineID == nil || *row.MachineID != *d.MachineID ||
		row.CompletionEventID == nil {
		return a, nil
	}
	if row.CreatedAt.After(a.UpdatedAt) {
		a.UpdatedAt = row.CreatedAt.UTC()
	}
	var record fabrication.ManufacturingRecord
	if err := json.Unmarshal(row.Record, &record); err != nil ||
		record.Format != fabrication.ManufacturingRecordFormat ||
		record.DispatchID != d.ID.String() || record.CommandID != d.CommandID.String() ||
		record.TaskID != d.TaskID.String() || record.MachineID != d.MachineID.String() {
		return a, nil
	}
	receipt, err := h.sources.UniqueCompletionReceipt(ctx, dispatch.CompletionEventTypes, *d.CommandID, *row.CompletionEventID)
	if err != nil {
		return nil, err
	}
	if receipt == nil || receipt.Data["machine_id"] != d.MachineID.String() ||
		receipt.Data["task_id"] != d.TaskID.String() || !receipt.CreatedAt.Equal(record.ServerRecordedAt) {
		return a, nil
	}
	if receipt.Type == "machine.job_completed" {
		jobID, _ := receipt.Data["job_id"].(string)
		if receipt.Data["job_status"] != "complete" || (jobID != d.TaskID.String() && jobID != d.CommandID.String()) {
			return a, nil
		}
	} else if receipt.Data["status"] != "completed" || receipt.Data["command_type"] != "start_job" {
		return a, nil
	}
	a.EndedAt, a.ClockBasis = dispatchEndTime(record, receipt)
	return a, nil
}

func dispatchEndTime(record fabrication.ManufacturingRecord, receipt *repositories.CompletionEvent) (*time.Time, string) {
	if receipt.Type == "machine.job_completed" {
		broker := observedTime(record.BrokerReceivedAt, receipt.Data["host_received_at"])
		printer := observedTime(record.PrinterReportedAt, receipt.Data["printer_reported_at"])
		// Sparkplug may copy the receive time into printer_reported_at
		// when the device omitted a timestamp. A later device timestamp
		// also cannot establish when completion occurred on this clock.
		if broker != nil {
			if printer != nil && printer.Before(*broker) {
				return printer, "printer_reported"
			}
			return broker, "broker_received"
		}
	}
	t := record.ServerRecordedAt.UTC()
	if !t.IsZero() {
		return &t, "server_recorded"
	}
	return nil, "unavailable"
}

func observedTime(recorded *time.Time, reported any) *time.Time {
	if recorded == nil || recorded.IsZero() {
		return nil
	}
	raw, ok := reported.(string)
	if !ok {
		return nil
	}
	received, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil || !received.Equal(*recorded) {
		return nil
	}
	utc := received.UTC()
	return &utc
}

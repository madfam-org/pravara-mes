package api

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/madfam-org/pravara-mes/apps/pravara-api/internal/db/repositories"
	"github.com/madfam-org/pravara-mes/apps/pravara-api/internal/fabrication"
)

func TestDispatchEndTimeQualifiesTheSourceClock(t *testing.T) {
	printer := time.Date(2026, 12, 8, 3, 40, 0, 0, time.UTC)
	broker := printer.Add(time.Second)
	server := broker.Add(time.Second)
	afterReceipt := broker.Add(time.Millisecond)
	for _, tc := range []struct {
		name       string
		kind       string
		printer    *time.Time
		payloadEnd time.Time
		rawBroker  any
		basis      string
		end        time.Time
	}{
		{"device clock", "machine.job_completed", &printer, printer, broker.Format(time.RFC3339Nano), "printer_reported", printer},
		{"host fallback", "machine.job_completed", &broker, broker, broker.Format(time.RFC3339Nano), "broker_received", broker},
		{"device clock ahead of receipt", "machine.job_completed", &afterReceipt, afterReceipt, broker.Format(time.RFC3339Nano), "broker_received", broker},
		{"device value differs from stored receipt", "machine.job_completed", &printer, afterReceipt, broker.Format(time.RFC3339Nano), "broker_received", broker},
		{"host observation unavailable", "machine.job_completed", &printer, printer, nil, "server_recorded", server},
		{"legacy task completion", "task.job_completed", nil, time.Time{}, nil, "server_recorded", server},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := fabrication.ManufacturingRecord{PrinterReportedAt: tc.printer, BrokerReceivedAt: &broker, ServerRecordedAt: server}
			receipt := &repositories.CompletionEvent{Type: tc.kind, Data: map[string]any{
				"printer_reported_at": tc.payloadEnd.Format(time.RFC3339Nano), "host_received_at": tc.rawBroker,
			}}
			end, basis := dispatchEndTime(record, receipt)
			assert.Equal(t, tc.basis, basis)
			assert.Equal(t, &tc.end, end)
		})
	}
}

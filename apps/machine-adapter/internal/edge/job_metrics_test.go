package edge

import (
	"testing"
	"time"

	"github.com/madfam-org/pravara-mes/apps/machine-adapter/internal/adapters"
	"github.com/madfam-org/pravara-mes/packages/sparkplug"
	"github.com/madfam-org/pravara-mes/packages/sparkplug/host"
	"github.com/madfam-org/pravara-mes/packages/sparkplug/host/hosttest"
	pb "github.com/madfam-org/pravara-mes/packages/sparkplug/sparkplugpb"
)

func TestPolledJobStatusCarriesJobIDToHost(t *testing.T) {
	const deviceID = "test-printer"
	now := time.Date(2026, 12, 8, 3, 40, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		from sparkplug.JobStatus
		snap adapters.JobState
		want sparkplug.JobStatus
	}{
		{"printing", sparkplug.JobQueued, adapters.JobStatePrinting, sparkplug.JobPrinting},
		{"complete", sparkplug.JobPrinting, adapters.JobStateComplete, sparkplug.JobComplete},
		{"failed", sparkplug.JobPrinting, adapters.JobStateFailed, sparkplug.JobFailed},
		{"cancelled", sparkplug.JobPrinting, adapters.JobStateCancelled, sparkplug.JobCancelled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			jobID := "tracked-job-" + tc.name
			d := &device{
				id:  deviceID,
				job: jobState{id: jobID, file: "part.gcode", status: tc.from},
				values: map[sparkplug.MetricName]any{
					sparkplug.MetricJobID: jobID, sparkplug.MetricJobStatus: string(tc.from),
					sparkplug.MetricTempsHotend: 210.0,
				},
			}
			aliases := sparkplug.NewAliasTable()
			store := hosttest.New()
			store.RegisterNode("test-tenant", testGroup, testEdge)
			store.RegisterDevice(testGroup, testEdge, deviceID)
			engine := host.New(host.Options{Store: store})
			key := hosttest.DeviceKey(testGroup, testEdge, deviceID)
			nodeTopic, err := sparkplug.NodeTopic(testGroup, sparkplug.NBIRTH, testEdge)
			if err != nil {
				t.Fatal(err)
			}
			birthTopic, err := sparkplug.DeviceTopic(testGroup, sparkplug.DBIRTH, testEdge, deviceID)
			if err != nil {
				t.Fatal(err)
			}
			dataTopic, err := sparkplug.DeviceTopic(testGroup, sparkplug.DDATA, testEdge, deviceID)
			if err != nil {
				t.Fatal(err)
			}
			receive := func(topic string, p *pb.Payload, err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
				encoded, err := sparkplug.Encode(p)
				if err != nil {
					t.Fatal(err)
				}
				engine.HandleMessage(t.Context(), topic, encoded, now.Add(time.Second))
			}
			nodeBirth, err := sparkplug.NodeBirth(0, 0, now, aliases)
			receive(nodeTopic, nodeBirth, err)
			birthMetrics, err := d.birthMetricsLocked(now)
			if err != nil {
				t.Fatal(err)
			}
			deviceBirth, err := sparkplug.DeviceBirth(deviceID, 1, now, aliases, birthMetrics)
			receive(birthTopic, deviceBirth, err)

			snapshot := adapters.PrinterSnapshot{JobFile: "part.gcode", JobState: tc.snap}
			var changed []sparkplug.MetricName
			d.trackJobLocked(snapshot, now, time.Minute, &changed)
			emit := func(seq uint64, names []sparkplug.MetricName, wantCount int) host.DeviceReport {
				t.Helper()
				metrics, err := d.metricsLocked(names, now, false)
				if err != nil {
					t.Fatal(err)
				}
				if len(metrics) != wantCount {
					t.Fatalf("metric count = %d, want %d for %v", len(metrics), wantCount, names)
				}
				payload, err := sparkplug.DeviceData(deviceID, seq, now, aliases, metrics)
				receive(dataTopic, payload, err)
				reports := store.ReportsFor(key)
				if len(reports) != int(seq) {
					t.Fatalf("host received %d reports after sequence %d", len(reports), seq)
				}
				return reports[len(reports)-1]
			}
			report := emit(2, changed, 2)
			if report.Birth || report.Values[sparkplug.MetricJobID] != jobID ||
				report.Values[sparkplug.MetricJobStatus] != string(tc.want) ||
				!report.MetricTimes[sparkplug.MetricJobStatus].Equal(now) {
				t.Fatalf("changed DDATA did not bind the job in one report: %+v", report)
			}

			var repeat []sparkplug.MetricName
			d.trackJobLocked(snapshot, now, time.Minute, &repeat)
			if len(repeat) != 0 {
				t.Fatalf("a duplicate observation emitted a new delta: %v", repeat)
			}
			emit(3, []sparkplug.MetricName{sparkplug.MetricJobID, sparkplug.MetricJobStatus}, 2)
			temperature := emit(4, []sparkplug.MetricName{sparkplug.MetricTempsHotend}, 1)
			if _, ok := temperature.Values[sparkplug.MetricJobID]; ok {
				t.Fatal("unrelated DDATA carried job identity")
			}
		})
	}
}

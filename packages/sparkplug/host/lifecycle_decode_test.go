package host

import (
	"testing"
	"time"

	"github.com/madfam-org/pravara-mes/packages/sparkplug"
	pb "github.com/madfam-org/pravara-mes/packages/sparkplug/sparkplugpb"
)

func TestDecodeMetricsWithholdsAnAmbiguousLifecyclePair(t *testing.T) {
	const device = "fixture"
	now := time.Now().UTC().Truncate(time.Millisecond)
	aliases := sparkplug.NewAliasTable()
	for _, name := range []sparkplug.MetricName{
		sparkplug.MetricJobID, sparkplug.MetricJobLifecycleObservation, sparkplug.MetricStateStatus,
	} {
		aliases.Assign(device, name, pb.DataType_String)
	}
	metric := func(name sparkplug.MetricName, value string) *pb.Payload_Metric {
		t.Helper()
		m, err := sparkplug.NewContractMetric(name, value, now)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	id := metric(sparkplug.MetricJobID, "job-a")
	anotherID := metric(sparkplug.MetricJobID, "job-b")
	observation := metric(sparkplug.MetricJobLifecycleObservation, "opaque wire value")
	anotherObservation := metric(sparkplug.MetricJobLifecycleObservation, "another value")
	status := metric(sparkplug.MetricStateStatus, "printing")
	for _, tc := range []struct {
		name      string
		jobID     string
		metrics   []*pb.Payload_Metric
		preserved bool
	}{
		{"paired", "job-a", []*pb.Payload_Metric{id, observation}, true},
		{"missing identity", "", []*pb.Payload_Metric{observation}, false},
		{"duplicate identity", "job-b", []*pb.Payload_Metric{id, anotherID, observation}, false},
		{"duplicate observation", "job-a", []*pb.Payload_Metric{id, observation, anotherObservation}, false},
		{"legacy duplicate without observation", "job-b", []*pb.Payload_Metric{id, anotherID}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload, err := sparkplug.DeviceData(device, 1, now, aliases, append(tc.metrics, status))
			if err != nil {
				t.Fatal(err)
			}
			values, stamps, err := decodeMetrics(payload, device, aliases)
			if err != nil {
				t.Fatal(err)
			}
			_, read := values[sparkplug.MetricJobLifecycleObservation]
			_, timeRead := stamps[sparkplug.MetricJobLifecycleObservation]
			jobID, _ := values[sparkplug.MetricJobID].(string)
			if read != tc.preserved || timeRead != tc.preserved || jobID != tc.jobID ||
				values[sparkplug.MetricStateStatus] != "printing" {
				t.Fatalf("unexpected decoded metrics %v with timestamps %v", values, stamps)
			}
		})
	}
}

package sparkplug

// JobLifecyclePhase describes a job state transition observed at the edge.
type JobLifecyclePhase string

const (
	JobLifecycleStarted     JobLifecyclePhase = "started"
	JobLifecyclePaused      JobLifecyclePhase = "paused"
	JobLifecycleResumed     JobLifecyclePhase = "resumed"
	JobLifecycleCompleted   JobLifecyclePhase = "completed"
	JobLifecycleFailed      JobLifecyclePhase = "failed"
	JobLifecycleCancelled   JobLifecyclePhase = "cancelled"
	JobLifecycleInterrupted JobLifecyclePhase = "interrupted"
)

// JobLifecycleObservation is the JSON string carried by
// Job/LifecycleObservation. A DDATA observation pairs with Job/Id. The
// metric is null in DBIRTH. ElapsedNS is decimal nanoseconds on the same
// monotonic edge clock and ObservedAt is the edge's UTC observation, not
// the controller's internal transition time.
type JobLifecycleObservation struct {
	CommandID      string            `json:"command_id"`
	JobID          string            `json:"job_id"`
	ObserverID     string            `json:"observer_id"`
	ArtifactSHA256 string            `json:"artifact_sha256"`
	Sequence       uint64            `json:"sequence"`
	Phase          JobLifecyclePhase `json:"phase"`
	ElapsedNS      string            `json:"elapsed_ns"`
	ObservedAt     string            `json:"observed_at"`
}

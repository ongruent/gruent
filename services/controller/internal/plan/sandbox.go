package plan

import (
	"errors"
	"fmt"
)

// Bounds of the operator's sandbox limits that have no user-configured counterpart.
const (
	// MinCPUMillis keeps a worker's CPU limit high enough for the JVM to start. It also catches limits given
	// in cores instead of millicores.
	MinCPUMillis = 100
	MaxCPUMillis = 64000

	MaxTriggersPerMinute = 100000
)

// SandboxLimits are the operator's limits for sandbox deployments. A nil limit is off. They are applied to
// sandbox plans only.
type SandboxLimits struct {
	// MemoryMiB, MaxConcurrentExecutions and MaxQueuedExecutions cap the channel's own settings.
	MemoryMiB               *int
	MaxConcurrentExecutions *int
	MaxQueuedExecutions     *int
	// CPUMillis is the CPU limit of the worker, in thousandths of a core.
	CPUMillis *int
	// MaxTriggersPerMinute bounds the executions that triggers can start in any 60 seconds.
	MaxTriggersPerMinute *int
}

// Validate reports every limit that is out of range.
func (l SandboxLimits) Validate() error {
	var problems []error
	check := func(name string, value *int, minimum, maximum int) {
		if value != nil && (*value < minimum || *value > maximum) {
			problems = append(problems, fmt.Errorf("sandbox %s limit must be between %d and %d, got %d", name, minimum, maximum, *value))
		}
	}
	check("memory (MiB)", l.MemoryMiB, MinMemoryMiB, MaxMemoryMiB)
	check("CPU (millicores)", l.CPUMillis, MinCPUMillis, MaxCPUMillis)
	check("concurrent executions", l.MaxConcurrentExecutions, MinConcurrentExecutions, MaxConcurrentExecutions)
	check("queued executions", l.MaxQueuedExecutions, 0, MaxQueuedExecutions)
	check("triggers per minute", l.MaxTriggersPerMinute, 1, MaxTriggersPerMinute)
	return errors.Join(problems...)
}

// Apply returns the policies with the limits applied.
func (l SandboxLimits) Apply(policies Policies) Policies {
	limit := func(value *int, limit *int) {
		if limit != nil {
			*value = min(*value, *limit)
		}
	}
	resources := &policies.Deployment.Resources
	limit(&resources.MemoryMiB, l.MemoryMiB)
	// The full budget is always reserved (see Resources).
	resources.MemoryReservationMiB = resources.MemoryMiB
	if l.CPUMillis != nil {
		resources.CPUMillis = *l.CPUMillis
	}
	limit(&policies.Runtime.Concurrency.MaxConcurrentExecutions, l.MaxConcurrentExecutions)
	limit(&policies.Runtime.Concurrency.MaxQueuedExecutions, l.MaxQueuedExecutions)
	if l.MaxTriggersPerMinute != nil {
		policies.Runtime.RateLimit = &RateLimit{MaxTriggersPerMinute: *l.MaxTriggersPerMinute}
	}
	return policies
}

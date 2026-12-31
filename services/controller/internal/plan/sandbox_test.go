package plan

import (
	"strings"
	"testing"
)

func TestSandboxLimitsRejectValuesOutOfRange(t *testing.T) {
	value := func(v int) *int { return &v }
	if err := (SandboxLimits{}).Validate(); err != nil {
		t.Fatalf("limits that are off must be valid: %v", err)
	}
	valid := SandboxLimits{MemoryMiB: value(64), CPUMillis: value(500), MaxConcurrentExecutions: value(1), MaxQueuedExecutions: value(0), MaxTriggersPerMinute: value(1)}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	invalid := SandboxLimits{MemoryMiB: value(63), CPUMillis: value(2), MaxConcurrentExecutions: value(0), MaxQueuedExecutions: value(-1), MaxTriggersPerMinute: value(0)}
	err := invalid.Validate()
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, name := range []string{"memory", "CPU", "concurrent", "queued", "triggers"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error does not mention %s: %v", name, err)
		}
	}
}

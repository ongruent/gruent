package compiler

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/ongruent/gruent/services/controller/internal/plan"
)

func compileFor(t *testing.T, environment string, limits plan.SandboxLimits, config []byte) *Artifacts {
	t.Helper()
	in := input(config)
	in.Environment, in.DeploymentID, in.SandboxLimits = environment, "d1", limits
	result, err := Compile(context.Background(), in, resolver)
	if err != nil {
		t.Fatal(err)
	}
	if result.HasErrors() {
		t.Fatalf("unexpected diagnostics: %+v", result.Diagnostics)
	}
	return result.Artifacts
}

func limit(value int) *int { return &value }

func TestSandboxLimitsOnlyApplyToTheSandboxPlan(t *testing.T) {
	config := channel(func(config map[string]any) {
		config["runtime"].(map[string]any)["maxQueuedExecutions"] = 20
	})
	limits := plan.SandboxLimits{
		MemoryMiB: limit(128), CPUMillis: limit(500), MaxConcurrentExecutions: limit(2), MaxQueuedExecutions: limit(0), MaxTriggersPerMinute: limit(30),
	}

	sandbox := compileFor(t, "sandbox", limits, config)
	resources, runtime := sandbox.Plan.Policies.Deployment.Resources, sandbox.Plan.Policies.Runtime
	if resources.MemoryMiB != 128 || resources.MemoryReservationMiB != 128 || resources.CPUMillis != 500 {
		t.Fatalf("unexpected resources %+v", resources)
	}
	if runtime.Concurrency != (plan.Concurrency{MaxConcurrentExecutions: 2}) || runtime.RateLimit == nil || runtime.RateLimit.MaxTriggersPerMinute != 30 {
		t.Fatalf("unexpected runtime policy %+v", runtime)
	}
	if sandbox.Routing.Concurrency != runtime.Concurrency {
		t.Fatalf("the routing artifact has other limits: %+v", sandbox.Routing.Concurrency)
	}

	limited := compileFor(t, "production", limits, config)
	unlimited := compileFor(t, "production", plan.SandboxLimits{}, config)
	if !bytes.Equal(limited.EncodedPlan.Data, unlimited.EncodedPlan.Data) || limited.EncodedRouting.Version != unlimited.EncodedRouting.Version {
		t.Fatal("sandbox limits changed the production plan")
	}
	// Existing production plans keep their versions, so the new fields must not appear in them.
	for _, field := range []string{"cpuMillis", "rateLimit"} {
		if strings.Contains(string(limited.EncodedPlan.Data), field) {
			t.Errorf("the production plan contains %s", field)
		}
	}
}

func TestSandboxLimitsAreOffByDefault(t *testing.T) {
	sandbox := compileFor(t, "sandbox", plan.SandboxLimits{}, channel(nil)).Plan.Policies
	production := compileFor(t, "production", plan.SandboxLimits{}, channel(nil)).Plan.Policies
	if sandbox != production {
		t.Fatalf("sandbox policies %+v differ from production's %+v", sandbox, production)
	}
}

func TestSandboxLimitsNeverRaiseTheChannelsSettings(t *testing.T) {
	limits := plan.SandboxLimits{MemoryMiB: limit(4096), MaxConcurrentExecutions: limit(100), MaxQueuedExecutions: limit(100)}
	limited := compileFor(t, "sandbox", limits, channel(nil)).Plan.Policies
	if want := compileFor(t, "sandbox", plan.SandboxLimits{}, channel(nil)).Plan.Policies; limited != want {
		t.Fatalf("got %+v, want %+v", limited, want)
	}
}

func TestSandboxLimitsDoNotHideAnInvalidSetting(t *testing.T) {
	in := input(channel(func(config map[string]any) {
		config["runtime"].(map[string]any)["memoryMiB"] = plan.MaxMemoryMiB + 1
	}))
	in.Environment, in.DeploymentID, in.SandboxLimits = "sandbox", "d1", plan.SandboxLimits{MemoryMiB: limit(128)}
	result, err := Compile(context.Background(), in, resolver)
	if err != nil || !result.HasErrors() {
		t.Fatalf("expected the channel's memory budget to be rejected, got %+v, %v", result, err)
	}
}

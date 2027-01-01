package api

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	pb "github.com/ongruent/gruent/libs/protocols/controller"
	"github.com/ongruent/gruent/services/controller/internal/compiler"
	"github.com/ongruent/gruent/services/controller/internal/deployments"
	"github.com/ongruent/gruent/services/controller/internal/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestChannelStatus(t *testing.T) {
	plan := &deployments.ArtifactRef{Version: "sha256:v2"}
	cases := map[string]struct {
		state deployments.State
		want  pb.ChannelStatus
	}{
		"prepared but not acknowledged": {
			state: deployments.State{DesiredState: deployments.DesiredPublished, Plan: plan, PreparationStatus: deployments.PreparationReady, ObservedStatus: deployments.ObservedUnknown},
			want:  pb.ChannelStatus_UNKNOWN,
		},
		"acknowledged": {
			state: deployments.State{DesiredState: deployments.DesiredPublished, Plan: plan, PreparationStatus: deployments.PreparationReady, ObservedStatus: deployments.ObservedApplied, ObservedVersion: "sha256:v2"},
			want:  pb.ChannelStatus_PUBLISHED,
		},
		"older version acknowledged": {
			state: deployments.State{DesiredState: deployments.DesiredPublished, Plan: plan, PreparationStatus: deployments.PreparationReady, ObservedStatus: deployments.ObservedApplied, ObservedVersion: "sha256:v1"},
			want:  pb.ChannelStatus_UNKNOWN,
		},
		"runtime failed": {
			state: deployments.State{DesiredState: deployments.DesiredPublished, Plan: plan, PreparationStatus: deployments.PreparationReady, ObservedStatus: deployments.ObservedFailed, ObservedVersion: "sha256:v2"},
			want:  pb.ChannelStatus_ERROR,
		},
		"preparation failed": {
			state: deployments.State{DesiredState: deployments.DesiredPublished, Plan: plan, PreparationStatus: deployments.PreparationFailed, ObservedStatus: deployments.ObservedApplied, ObservedVersion: "sha256:v2"},
			want:  pb.ChannelStatus_ERROR,
		},
		"unpublished but not acknowledged": {
			state: deployments.State{DesiredState: deployments.DesiredUnpublished, Plan: plan, PreparationStatus: deployments.PreparationReady, ObservedStatus: deployments.ObservedApplied, ObservedVersion: "sha256:v2"},
			want:  pb.ChannelStatus_UNKNOWN,
		},
		"stopped": {
			state: deployments.State{DesiredState: deployments.DesiredUnpublished, Plan: plan, PreparationStatus: deployments.PreparationReady, ObservedStatus: deployments.ObservedStopped},
			want:  pb.ChannelStatus_UNPUBLISHED,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := channelStatus(tc.state); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

type fakeDeployments struct {
	// environment receives the environment of the last call, if set.
	environment *string
	state       deployments.State
	session     deployments.Session
	result      *compiler.Result
	err         error
}

func (f fakeDeployments) Publish(_ context.Context, _, environment string) (deployments.State, error) {
	if f.environment != nil {
		*f.environment = environment
	}
	return f.state, f.err
}

func (f fakeDeployments) Unpublish(_ context.Context, _, environment string) (deployments.State, error) {
	if f.environment != nil {
		*f.environment = environment
	}
	return f.state, f.err
}

func (f fakeDeployments) Status(_ context.Context, _, environment string) (deployments.State, error) {
	if f.environment != nil {
		*f.environment = environment
	}
	return f.state, f.err
}

func (f fakeDeployments) StartSandbox(context.Context, string) (deployments.Session, error) {
	return f.session, f.err
}

func (f fakeDeployments) StopSandbox(context.Context, string) (deployments.Session, error) {
	return f.session, f.err
}

func (f fakeDeployments) Sandbox(context.Context, string) (deployments.Session, error) {
	return f.session, f.err
}

func (f fakeDeployments) TriggerTimer(context.Context, string) (string, error) {
	return "i1", f.err
}

func (f fakeDeployments) DeleteDeployments(context.Context, string) error {
	return f.err
}

func (f fakeDeployments) CompileDraft(context.Context, deployments.DraftRequest) (*compiler.Result, error) {
	return f.result, f.err
}

func (f fakeDeployments) InputTarget(_ context.Context, channelID string) (*compiler.InputTarget, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &compiler.InputTarget{ChannelID: channelID, Method: "POST", ResponseMode: "sync", TimeoutMs: 30000, MaxConcurrentExecutions: 4}, nil
}

func (f fakeDeployments) CompileStep(_ context.Context, _ string, _ []byte, upstream *types.Type) (*compiler.StepResult, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &compiler.StepResult{Diagnostics: []compiler.Diagnostic{}, Types: types.Resolved{StepID: "n1", Input: upstream, Output: upstream}}, nil
}

func TestPublishErrors(t *testing.T) {
	cases := map[string]struct {
		err  error
		want codes.Code
	}{
		"not found":     {deployments.ErrNotFound, codes.NotFound},
		"compile error": {&deployments.PreparationError{Stage: deployments.StageCompile, Err: &compiler.Error{Diagnostics: []compiler.Diagnostic{{Severity: "error", Message: "bad"}}}}, codes.InvalidArgument},
		"upload error":  {&deployments.PreparationError{Stage: deployments.StageUpload, Err: errors.New("down")}, codes.Unavailable},
		"other":         {errors.New("boom"), codes.Internal},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			server := newControllerGRPC(fakeDeployments{err: tc.err})
			_, err := server.Publish(context.Background(), &pb.PublishRequest{ChannelId: "c1"})
			if got := status.Code(err); got != tc.want {
				t.Fatalf("got %v, want %v (%v)", got, tc.want, err)
			}
		})
	}
}

func TestRequestsSelectAnEnvironment(t *testing.T) {
	ctx := context.Background()
	var got string
	server := newControllerGRPC(fakeDeployments{environment: &got, state: deployments.State{ID: "d1", Environment: deployments.EnvironmentSandbox}})
	calls := map[string]func(pb.Environment) (*pb.Deployment, error){
		"publish": func(environment pb.Environment) (*pb.Deployment, error) {
			response, err := server.Publish(ctx, &pb.PublishRequest{ChannelId: "c1", Environment: environment})
			return response.GetDeployment(), err
		},
		"unpublish": func(environment pb.Environment) (*pb.Deployment, error) {
			response, err := server.Unpublish(ctx, &pb.UnpublishRequest{ChannelId: "c1", Environment: environment})
			return response.GetDeployment(), err
		},
		"status": func(environment pb.Environment) (*pb.Deployment, error) {
			response, err := server.Status(ctx, &pb.StatusRequest{ChannelId: "c1", Environment: environment})
			return response.GetDeployment(), err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			for environment, want := range map[pb.Environment]string{
				pb.Environment_ENVIRONMENT_UNSPECIFIED: deployments.EnvironmentProduction,
				pb.Environment_ENVIRONMENT_PRODUCTION:  deployments.EnvironmentProduction,
				pb.Environment_ENVIRONMENT_SANDBOX:     deployments.EnvironmentSandbox,
			} {
				deployment, err := call(environment)
				if err != nil || got != want {
					t.Fatalf("%v selected %q, want %q (%v)", environment, got, want, err)
				}
				if deployment.GetId() != "d1" || deployment.GetEnvironment() != pb.Environment_ENVIRONMENT_SANDBOX {
					t.Fatalf("the deployment is not identified: %v", deployment)
				}
			}
			if _, err := call(pb.Environment(9)); status.Code(err) != codes.InvalidArgument {
				t.Fatalf("got %v, want InvalidArgument", err)
			}
		})
	}
}

func TestTriggerTimer(t *testing.T) {
	ctx := context.Background()
	response, err := newControllerGRPC(fakeDeployments{}).TriggerTimer(ctx, &pb.TriggerTimerRequest{ChannelId: "c1"})
	if err != nil || response.GetInvocationId() != "i1" {
		t.Fatalf("unexpected response %v, %v", response, err)
	}
	if _, err := newControllerGRPC(fakeDeployments{}).TriggerTimer(ctx, &pb.TriggerTimerRequest{}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("got %v, want InvalidArgument", err)
	}
	for _, tc := range []struct {
		err  error
		want codes.Code
	}{
		{deployments.ErrSandboxNotRunning, codes.FailedPrecondition},
		{deployments.ErrNoTimer, codes.FailedPrecondition},
		{deployments.ErrNoAnswer, codes.DeadlineExceeded},
		{&deployments.LimitError{Reason: "limit reached"}, codes.ResourceExhausted},
	} {
		_, err := newControllerGRPC(fakeDeployments{err: tc.err}).TriggerTimer(ctx, &pb.TriggerTimerRequest{ChannelId: "c1"})
		if status.Code(err) != tc.want || status.Convert(err).Message() != tc.err.Error() {
			t.Fatalf("got %v, want %v: %v", err, tc.want, tc.err)
		}
	}
}

func TestDeleteDeployments(t *testing.T) {
	server := newControllerGRPC(fakeDeployments{})
	if _, err := server.DeleteDeployments(context.Background(), &pb.DeleteDeploymentsRequest{ChannelId: "c1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := server.DeleteDeployments(context.Background(), &pb.DeleteDeploymentsRequest{}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("got %v, want InvalidArgument", err)
	}
}

func TestStatusOfUnpublishedChannel(t *testing.T) {
	server := newControllerGRPC(fakeDeployments{err: deployments.ErrNotFound})
	response, err := server.Status(context.Background(), &pb.StatusRequest{ChannelId: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	if response.GetStatus() != pb.ChannelStatus_UNPUBLISHED || response.GetDeployment() != nil {
		t.Fatalf("unexpected response: %v", response)
	}
}

func TestCompile(t *testing.T) {
	server := newControllerGRPC(fakeDeployments{result: &compiler.Result{
		Diagnostics: []compiler.Diagnostic{{Severity: types.SeverityError, Code: "type_mismatch", Message: "bad", StepID: "n1"}},
		Types:       []types.Resolved{{StepID: "n1"}},
	}})
	response, err := server.Compile(context.Background(), &pb.CompileRequest{SpaceId: "s1", ChannelId: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	if response.GetValid() || len(response.GetDiagnostics()) != 1 || response.GetDiagnostics()[0].GetCode() != "type_mismatch" || response.GetPlanVersion() != "" {
		t.Fatalf("unexpected response: %v", response)
	}

	step, err := server.Compile(context.Background(), &pb.CompileRequest{SpaceId: "s1", StepConfig: []byte(`{}`), UpstreamType: []byte(`{"kind":"bytes"}`)})
	if err != nil {
		t.Fatal(err)
	}
	if !step.GetValid() || !strings.Contains(string(step.GetResolvedTypes()), `"kind":"bytes"`) {
		t.Fatalf("unexpected step response: %v", step)
	}

	for name, request := range map[string]*pb.CompileRequest{
		"no space":     {ChannelId: "c1"},
		"no target":    {SpaceId: "s1"},
		"invalid type": {SpaceId: "s1", StepConfig: []byte(`{}`), UpstreamType: []byte(`{"kind":1}`)},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := server.Compile(context.Background(), request); status.Code(err) != codes.InvalidArgument {
				t.Fatalf("got %v, want InvalidArgument", err)
			}
		})
	}
}

func TestInputTarget(t *testing.T) {
	server := newControllerGRPC(fakeDeployments{})
	response, err := server.InputTarget(context.Background(), &pb.InputTargetRequest{ChannelId: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	if response.GetMethod() != "POST" || response.GetResponseMode() != "sync" || response.GetTimeoutMs() != 30000 || response.GetMaxConcurrentExecutions() != 4 {
		t.Fatalf("unexpected input target: %+v", response)
	}
	if _, err := server.InputTarget(context.Background(), &pb.InputTargetRequest{}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("missing channel error = %v; want InvalidArgument", err)
	}
}

func TestSandboxSessions(t *testing.T) {
	ctx := context.Background()
	ready := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	server := newControllerGRPC(fakeDeployments{session: deployments.Session{
		ID: "s1", ChannelID: "c1", ChannelVersion: 3, Status: deployments.SessionFailed, FailureReason: "out of memory", StartedAt: ready, ReadyAt: &ready,
	}})
	started, err := server.StartSandbox(ctx, &pb.StartSandboxRequest{ChannelId: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	session := started.GetSession()
	if session.GetId() != "s1" || session.GetChannelVersion() != 3 || session.GetStatus() != "failed" || session.GetFailureReason() != "out of memory" ||
		!session.GetReadyAt().AsTime().Equal(ready) || session.ExpiresAt != nil {
		t.Fatalf("unexpected session %+v", session)
	}
	if _, err := server.StopSandbox(ctx, &pb.StopSandboxRequest{}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected InvalidArgument without a channel, got %v", err)
	}

	never, err := newControllerGRPC(fakeDeployments{err: deployments.ErrNotFound}).GetSandbox(ctx, &pb.GetSandboxRequest{ChannelId: "c1"})
	if err != nil || never.Session != nil {
		t.Fatalf("expected no session, got %+v, %v", never, err)
	}
	for err, want := range map[error]codes.Code{
		deployments.ErrSandboxActive: codes.AlreadyExists, deployments.ErrSandboxCleanup: codes.Unavailable,
		deployments.ErrNoVersion: codes.FailedPrecondition, deployments.ErrSandboxUnavailable: codes.FailedPrecondition,
	} {
		if _, got := newControllerGRPC(fakeDeployments{err: err}).StartSandbox(ctx, &pb.StartSandboxRequest{ChannelId: "c1"}); status.Code(got) != want {
			t.Errorf("%v: got %v, want %v", err, got, want)
		}
	}
}

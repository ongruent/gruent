package testrunsCreate

import (
	"context"
	"net"
	"testing"

	gruenthttp "github.com/ongruent/gruent/libs/http"
	"github.com/ongruent/gruent/libs/id"
	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"github.com/ongruent/gruent/services/http-api/config"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
)

type localRunner struct {
	testrunner.UnimplementedTestRunnerServiceServer
	started *testrunner.StartRunRequest
}

func (s *localRunner) StartRun(_ context.Context, request *testrunner.StartRunRequest) (*testrunner.StartRunResponse, error) {
	if err := request.Validate(10000); err != nil {
		return nil, err
	}
	s.started = request
	return &testrunner.StartRunResponse{Run: &testrunner.Run{RunId: request.RunId}}, nil
}

func TestExecuteStartsRun(t *testing.T) {
	stubScope(t, "space-1")
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	runner := &localRunner{}
	testrunner.RegisterTestRunnerServiceServer(server, runner)
	go server.Serve(listener)
	t.Cleanup(func() {
		server.Stop()
		listener.Close()
	})

	oldConfig := config.VaultConf
	oldGenerator := id.Generator
	config.VaultConf = &config.VaultConfig{E2EGrpcServiceUrl: listener.Addr().String(), E2EMaxTotalInputs: 10000}
	id.Generator = &id.MockStandardIdGenerator{}
	t.Cleanup(func() {
		config.VaultConf = oldConfig
		id.Generator = oldGenerator
	})

	request := &gruenthttp.Request[Input]{
		Context: context.Background(), Span: trace.SpanFromContext(context.Background()),
		Input: Input{
			SpaceId: "space-1", ChannelId: "channel-1",
			Payloads:        []inputPayload{{ID: "payload-1", ContentType: "application/json", Body: `{"value":1}`}},
			DurationSeconds: 60, MaxRequestsPerSecond: 10, LifecycleCurve: "LINEAR",
		},
	}
	output, err := execute(request)
	if err != nil {
		t.Fatal(err)
	}
	if output.Id != "rgruentidstub" || runner.started == nil {
		t.Fatalf("output = %+v, started = %+v", output, runner.started)
	}
	started := runner.started
	if started.PlanFingerprint != "" || started.MaxTotalInputs != 0 {
		t.Fatalf("service defaults were not preserved: %+v", started)
	}
	if started.OrgId != "org-1" || started.SpaceId != "space-1" || started.ChannelId != "channel-1" ||
		started.Duration.AsDuration().Seconds() != 60 || started.LifecycleCurve != testrunner.LifecycleCurve_LIFECYCLE_CURVE_LINEAR ||
		len(started.Payloads) != 1 || string(started.Payloads[0].Body) != `{"value":1}` {
		t.Fatalf("unexpected StartRun request: %+v", started)
	}
}

func TestExecuteRejectsCrossSpaceChannel(t *testing.T) {
	stubScope(t, "space-2")
	request := &gruenthttp.Request[Input]{
		Context: context.Background(), Span: trace.SpanFromContext(context.Background()),
		Input: Input{SpaceId: "space-1", ChannelId: "channel-1"},
	}
	if _, err := execute(request); err == nil {
		t.Fatal("expected a cross-space channel to be rejected")
	}
}

package testrunsGet

import (
	"context"
	"encoding/json"
	"net"
	"testing"

	"github.com/gofiber/fiber/v2"
	gruenthttp "github.com/ongruent/gruent/libs/http"
	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"github.com/ongruent/gruent/services/http-api/config"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
)

type localRunner struct {
	testrunner.UnimplementedTestRunnerServiceServer
	run *testrunner.Run
}

func (s *localRunner) GetRun(_ context.Context, request *testrunner.GetRunRequest) (*testrunner.GetRunResponse, error) {
	return &testrunner.GetRunResponse{Run: s.run}, nil
}

func setupRunner(t *testing.T, run *testrunner.Run) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	testrunner.RegisterTestRunnerServiceServer(server, &localRunner{run: run})
	go server.Serve(listener)
	oldConfig := config.VaultConf
	config.VaultConf = &config.VaultConfig{E2EGrpcServiceUrl: listener.Addr().String()}
	t.Cleanup(func() {
		server.Stop()
		listener.Close()
		config.VaultConf = oldConfig
	})
}

func runRequest() *gruenthttp.Request[Input] {
	return &gruenthttp.Request[Input]{
		Context: context.Background(), Span: trace.SpanFromContext(context.Background()),
		Input: Input{SpaceId: "space-1", ChannelId: "channel-1", RunId: "run-1"},
	}
}

func TestExecuteGetsRun(t *testing.T) {
	setupRunner(t, &testrunner.Run{
		RunId: "run-1", Status: testrunner.RunStatus_RUN_STATUS_RUNNING,
		Configuration: &testrunner.RunConfiguration{SpaceId: "space-1", ChannelId: "channel-1"},
	})
	output, err := execute(runRequest())
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		RunID  string `json:"runId"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(output.Run, &report); err != nil {
		t.Fatal(err)
	}
	if report.RunID != "run-1" || report.Status != "RUN_STATUS_RUNNING" {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestExecuteRejectsRunOutsideSpace(t *testing.T) {
	setupRunner(t, &testrunner.Run{
		RunId: "run-1", Configuration: &testrunner.RunConfiguration{SpaceId: "space-2", ChannelId: "channel-1"},
	})
	_, err := execute(runRequest())
	fiberError, ok := err.(*fiber.Error)
	if !ok || fiberError.Code != fiber.StatusNotFound {
		t.Fatalf("error = %v; want 404", err)
	}
}

func TestExecuteRejectsRunOutsideChannel(t *testing.T) {
	setupRunner(t, &testrunner.Run{
		RunId: "run-1", Configuration: &testrunner.RunConfiguration{SpaceId: "space-1", ChannelId: "channel-2"},
	})
	_, err := execute(runRequest())
	fiberError, ok := err.(*fiber.Error)
	if !ok || fiberError.Code != fiber.StatusNotFound {
		t.Fatalf("error = %v; want 404", err)
	}
}

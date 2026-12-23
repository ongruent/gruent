package testruns

import (
	"context"
	"net"
	"net/http"
	"testing"

	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"github.com/ongruent/gruent/services/http-api/config"
	"google.golang.org/grpc"
)

type localRunner struct {
	testrunner.UnimplementedTestRunnerServiceServer
	started *testrunner.StartRunRequest
}

func (s *localRunner) StartRun(_ context.Context, request *testrunner.StartRunRequest) (*testrunner.StartRunResponse, error) {
	s.started = request
	return &testrunner.StartRunResponse{Run: runFromRequest(request)}, nil
}

func (s *localRunner) GetRun(_ context.Context, request *testrunner.GetRunRequest) (*testrunner.GetRunResponse, error) {
	if s.started == nil || request.RunId != s.started.RunId {
		return &testrunner.GetRunResponse{}, nil
	}
	return &testrunner.GetRunResponse{Run: runFromRequest(s.started)}, nil
}

func runFromRequest(request *testrunner.StartRunRequest) *testrunner.Run {
	return &testrunner.Run{
		RunId: request.RunId, Status: testrunner.RunStatus_RUN_STATUS_QUEUED,
		Configuration: &testrunner.RunConfiguration{
			OrgId: request.OrgId, SpaceId: request.SpaceId, ChannelId: request.ChannelId,
		},
	}
}

func TestHandlersWithRealGRPCClient(t *testing.T) {
	setupHandlerTest(t)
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
	config.VaultConf.E2EGrpcServiceUrl = listener.Addr().String()
	startRun = defaultStartRun
	getRun = defaultGetRun
	app := testApp()

	startResponse := request(t, app, http.MethodPost, "/channels/channel-1/test-runs?spaceId=space-1", validStartBody)
	if startResponse.StatusCode != http.StatusAccepted {
		t.Fatalf("start status = %d; want %d", startResponse.StatusCode, http.StatusAccepted)
	}
	if runner.started == nil {
		t.Fatal("gRPC service did not receive StartRun")
	}
	getResponse := request(t, app, http.MethodGet, "/channels/channel-1/test-runs/"+runner.started.RunId+"?spaceId=space-1", "")
	if getResponse.StatusCode != http.StatusOK {
		t.Fatalf("get status = %d; want %d", getResponse.StatusCode, http.StatusOK)
	}
}

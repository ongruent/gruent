// Package api exposes the E2E test runner over gRPC.
package api

import (
	"net"

	controller "github.com/ongruent/gruent/libs/protocols/controller"
	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"github.com/ongruent/gruent/services/e2e/internal/lifecycle"
	"github.com/ongruent/gruent/services/e2e/internal/readiness"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
)

// Server wraps the E2E gRPC server.
type Server struct {
	grpc *grpc.Server
	runs *lifecycle.Manager
}

// New constructs the test-runner API with bounded background run execution.
func New(controllerClient controller.ControllerServiceClient, maxTotalInputs uint64, maxConcurrentRuns int, executor lifecycle.Executor, reporter lifecycle.Reporter) (*Server, error) {
	runs, err := lifecycle.New(readiness.New(controllerClient), executor, reporter, maxTotalInputs, maxConcurrentRuns)
	if err != nil {
		return nil, err
	}
	grpcServer := grpc.NewServer(grpc.StatsHandler(otelgrpc.NewServerHandler()))
	testrunner.RegisterTestRunnerServiceServer(grpcServer, newTestRunnerGRPC(runs))
	return &Server{grpc: grpcServer, runs: runs}, nil
}

// Serve serves gRPC requests on listener until shutdown.
func (s *Server) Serve(listener net.Listener) error {
	return s.grpc.Serve(listener)
}

// GracefulStop stops accepting requests and waits for active RPCs.
func (s *Server) GracefulStop() {
	s.runs.Close()
	s.runs.Wait()
	s.grpc.GracefulStop()
}

// Stop immediately interrupts active RPCs.
func (s *Server) Stop() {
	s.runs.Close()
	s.grpc.Stop()
}

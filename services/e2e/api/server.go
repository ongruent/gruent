// Package api exposes the E2E test runner over gRPC.
package api

import (
	"net"

	controller "github.com/ongruent/gruent/libs/protocols/controller"
	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
)

// Server wraps the E2E gRPC server.
type Server struct {
	grpc *grpc.Server
}

// New constructs the test-runner API. The controller client and safety ceiling are retained for the
// lifecycle implementation; normal channel execution never calls this server.
func New(controllerClient controller.ControllerServiceClient, maxTotalInputs uint64) *Server {
	grpcServer := grpc.NewServer(grpc.StatsHandler(otelgrpc.NewServerHandler()))
	testrunner.RegisterTestRunnerServiceServer(grpcServer, newTestRunnerGRPC(controllerClient, maxTotalInputs))
	return &Server{grpc: grpcServer}
}

// Serve serves gRPC requests on listener until shutdown.
func (s *Server) Serve(listener net.Listener) error {
	return s.grpc.Serve(listener)
}

// GracefulStop stops accepting requests and waits for active RPCs.
func (s *Server) GracefulStop() {
	s.grpc.GracefulStop()
}

// Stop immediately interrupts active RPCs.
func (s *Server) Stop() {
	s.grpc.Stop()
}

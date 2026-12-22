package api

import (
	controller "github.com/ongruent/gruent/libs/protocols/controller"
	"github.com/ongruent/gruent/libs/protocols/testrunner"
)

// testRunnerGRPC registers the v1 surface now. Its embedded implementation returns Unimplemented
// until run lifecycle, readiness, execution, and persistence are added by their respective issues.
type testRunnerGRPC struct {
	testrunner.UnimplementedTestRunnerServiceServer
	controller     controller.ControllerServiceClient
	maxTotalInputs uint64
}

func newTestRunnerGRPC(controllerClient controller.ControllerServiceClient, maxTotalInputs uint64) *testRunnerGRPC {
	return &testRunnerGRPC{controller: controllerClient, maxTotalInputs: maxTotalInputs}
}

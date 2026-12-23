package gruenthttputil

import (
	"errors"
	"fmt"

	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"google.golang.org/protobuf/proto"
)

// ParseTestRunnerResponse extracts the run shared by test-runner RPC responses.
func ParseTestRunnerResponse(response proto.Message) (*testrunner.Run, error) {
	var run *testrunner.Run
	switch response := response.(type) {
	case *testrunner.StartRunResponse:
		run = response.Run
	case *testrunner.GetRunResponse:
		run = response.Run
	case *testrunner.CancelRunResponse:
		run = response.Run
	default:
		return nil, fmt.Errorf("unsupported test-runner response %T", response)
	}
	if run == nil {
		return nil, errors.New("test-runner response did not contain a run")
	}
	return run, nil
}

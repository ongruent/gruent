package gruenthttputil

import (
	"testing"

	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
)

func TestParseTestRunnerResponse(t *testing.T) {
	run := &testrunner.Run{RunId: "run-1"}
	responses := []struct {
		name     string
		response proto.Message
	}{
		{name: "start", response: &testrunner.StartRunResponse{Run: run}},
		{name: "get", response: &testrunner.GetRunResponse{Run: run}},
		{name: "cancel", response: &testrunner.CancelRunResponse{Run: run}},
	}
	for _, test := range responses {
		t.Run(test.name, func(t *testing.T) {
			parsed, err := ParseTestRunnerResponse(test.response)
			if err != nil || parsed != run {
				t.Fatalf("parsed = %p, err = %v; want %p, nil", parsed, err, run)
			}
		})
	}
}

func TestParseTestRunnerResponseRejectsInvalidResponses(t *testing.T) {
	if _, err := ParseTestRunnerResponse(&testrunner.GetRunResponse{}); err == nil {
		t.Fatal("expected an empty run rejection")
	}
	if _, err := ParseTestRunnerResponse(durationpb.New(1)); err == nil {
		t.Fatal("expected an unsupported response rejection")
	}
}

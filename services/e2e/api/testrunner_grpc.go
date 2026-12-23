package api

import (
	"context"
	"errors"

	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"github.com/ongruent/gruent/services/e2e/internal/lifecycle"
	"github.com/ongruent/gruent/services/e2e/internal/readiness"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type testRunnerGRPC struct {
	testrunner.UnimplementedTestRunnerServiceServer
	runs *lifecycle.Manager
}

func newTestRunnerGRPC(runs *lifecycle.Manager) *testRunnerGRPC {
	return &testRunnerGRPC{runs: runs}
}

func (s *testRunnerGRPC) StartRun(ctx context.Context, request *testrunner.StartRunRequest) (*testrunner.StartRunResponse, error) {
	run, err := s.runs.Start(ctx, request)
	if err != nil {
		return nil, startError(err)
	}
	return &testrunner.StartRunResponse{Run: run}, nil
}

func (s *testRunnerGRPC) GetRun(_ context.Context, request *testrunner.GetRunRequest) (*testrunner.GetRunResponse, error) {
	if request.GetRunId() == "" {
		return nil, status.Error(codes.InvalidArgument, "run ID is required")
	}
	run, err := s.runs.Get(request.GetRunId())
	if errors.Is(err, lifecycle.ErrRunNotFound) {
		return nil, status.Error(codes.NotFound, "test run not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "get test run")
	}
	return &testrunner.GetRunResponse{Run: run}, nil
}

func (s *testRunnerGRPC) CancelRun(_ context.Context, request *testrunner.CancelRunRequest) (*testrunner.CancelRunResponse, error) {
	if request.GetRunId() == "" {
		return nil, status.Error(codes.InvalidArgument, "run ID is required")
	}
	run, err := s.runs.Cancel(request.GetRunId())
	if errors.Is(err, lifecycle.ErrRunNotFound) {
		return nil, status.Error(codes.NotFound, "test run not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "cancel test run")
	}
	return &testrunner.CancelRunResponse{Run: run}, nil
}

func startError(err error) error {
	switch {
	case errors.Is(err, lifecycle.ErrClosed):
		return status.Error(codes.Unavailable, "test service is shutting down")
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, err.Error())
	}
	var readinessError *readiness.Error
	if errors.As(err, &readinessError) {
		switch readinessError.Code {
		case readiness.ErrorCodeInvalidRequest:
			return status.Error(codes.InvalidArgument, readinessError.Message)
		case readiness.ErrorCodeReadinessFailed:
			return status.Error(codes.Unavailable, readinessError.Message)
		default:
			return status.Error(codes.FailedPrecondition, readinessError.Message)
		}
	}
	return status.Error(codes.InvalidArgument, err.Error())
}

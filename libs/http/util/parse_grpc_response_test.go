package gruenthttputil

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/durationpb"
)

func TestHandleGRPCResponse(t *testing.T) {
	encoded, err := HandleGRPCResponse(durationpb.New(1500*time.Millisecond), nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != `"1.500s"` {
		t.Fatalf("response = %s; want 1.500s", encoded)
	}
}

func TestHandleGRPCResponseRejectsEmptyResponse(t *testing.T) {
	if _, err := HandleGRPCResponse(nil, nil); !isFiberError(err, fiber.StatusBadGateway) {
		t.Fatalf("nil response error = %v; want 502", err)
	}
	var duration *durationpb.Duration
	if _, err := HandleGRPCResponse(duration, nil); !isFiberError(err, fiber.StatusBadGateway) {
		t.Fatalf("typed nil response error = %v; want 502", err)
	}
}

func TestHandleGRPCResponseMapsErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{name: "bad request", err: status.Error(codes.InvalidArgument, "invalid run"), wantStatus: fiber.StatusBadRequest},
		{name: "out of range", err: status.Error(codes.OutOfRange, "too many"), wantStatus: fiber.StatusBadRequest},
		{name: "unauthenticated", err: status.Error(codes.Unauthenticated, "sign in"), wantStatus: fiber.StatusUnauthorized},
		{name: "forbidden", err: status.Error(codes.PermissionDenied, "denied"), wantStatus: fiber.StatusForbidden},
		{name: "not found", err: status.Error(codes.NotFound, "missing"), wantStatus: fiber.StatusNotFound},
		{name: "canceled", err: status.Error(codes.Canceled, "canceled"), wantStatus: fiber.StatusRequestTimeout},
		{name: "conflict", err: status.Error(codes.AlreadyExists, "exists"), wantStatus: fiber.StatusConflict},
		{name: "aborted", err: status.Error(codes.Aborted, "aborted"), wantStatus: fiber.StatusConflict},
		{name: "failed precondition", err: status.Error(codes.FailedPrecondition, "not ready"), wantStatus: fiber.StatusConflict},
		{name: "rate limited", err: status.Error(codes.ResourceExhausted, "limited"), wantStatus: fiber.StatusTooManyRequests},
		{name: "unimplemented", err: status.Error(codes.Unimplemented, "unimplemented"), wantStatus: fiber.StatusNotImplemented},
		{name: "unavailable", err: status.Error(codes.Unavailable, "unavailable"), wantStatus: fiber.StatusServiceUnavailable},
		{name: "timeout", err: status.Error(codes.DeadlineExceeded, "deadline"), wantStatus: fiber.StatusGatewayTimeout},
		{name: "context timeout", err: context.DeadlineExceeded, wantStatus: fiber.StatusGatewayTimeout},
		{name: "context canceled", err: context.Canceled, wantStatus: fiber.StatusRequestTimeout},
		{name: "internal", err: status.Error(codes.Internal, "internal"), wantStatus: fiber.StatusBadGateway},
		{name: "unknown", err: errors.New("unknown"), wantStatus: fiber.StatusBadGateway},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := HandleGRPCResponse(nil, test.err)
			if !isFiberError(err, test.wantStatus) {
				t.Fatalf("error = %v; want HTTP %d", err, test.wantStatus)
			}
		})
	}
}

func isFiberError(err error, code int) bool {
	fiberError, ok := err.(*fiber.Error)
	return ok && fiberError.Code == code
}

package gruenthttputil

import (
	"context"
	"errors"
	"reflect"

	"github.com/gofiber/fiber/v2"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// HandleGRPCResponse converts a protobuf response to JSON and maps RPC failures to HTTP errors.
func HandleGRPCResponse(response proto.Message, responseErr error) ([]byte, error) {
	if responseErr != nil {
		return nil, grpcHTTPError(responseErr)
	}
	if response == nil || (reflect.ValueOf(response).Kind() == reflect.Ptr && reflect.ValueOf(response).IsNil()) {
		return nil, fiber.NewError(fiber.StatusBadGateway)
	}
	encoded, err := (protojson.MarshalOptions{UseProtoNames: false}).Marshal(response)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadGateway)
	}
	return encoded, nil
}

func grpcHTTPError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return fiber.NewError(fiber.StatusGatewayTimeout, err.Error())
	}
	if errors.Is(err, context.Canceled) {
		return fiber.NewError(fiber.StatusRequestTimeout, err.Error())
	}
	grpcStatus := status.Convert(err)
	var httpStatus int
	switch grpcStatus.Code() {
	case codes.InvalidArgument, codes.OutOfRange:
		httpStatus = fiber.StatusBadRequest
	case codes.Unauthenticated:
		httpStatus = fiber.StatusUnauthorized
	case codes.PermissionDenied:
		httpStatus = fiber.StatusForbidden
	case codes.NotFound:
		httpStatus = fiber.StatusNotFound
	case codes.Canceled:
		httpStatus = fiber.StatusRequestTimeout
	case codes.AlreadyExists, codes.Aborted, codes.FailedPrecondition:
		httpStatus = fiber.StatusConflict
	case codes.ResourceExhausted:
		httpStatus = fiber.StatusTooManyRequests
	case codes.Unimplemented:
		httpStatus = fiber.StatusNotImplemented
	case codes.Unavailable:
		httpStatus = fiber.StatusServiceUnavailable
	case codes.DeadlineExceeded:
		httpStatus = fiber.StatusGatewayTimeout
	default:
		httpStatus = fiber.StatusBadGateway
	}
	return fiber.NewError(httpStatus, grpcStatus.Message())
}

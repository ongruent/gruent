package controller

import (
	"context"
	"net"
	"slices"
	"testing"

	pb "github.com/ongruent/gruent/libs/protocols/controller"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeController struct {
	pb.UnimplementedControllerServiceServer
	deleted []string
	failOn  string
}

func (f *fakeController) DeleteDeployments(_ context.Context, request *pb.DeleteDeploymentsRequest) (*pb.DeleteDeploymentsResponse, error) {
	if request.GetChannelId() == f.failOn {
		return nil, status.Error(codes.Internal, "internal error")
	}
	f.deleted = append(f.deleted, request.GetChannelId())
	return &pb.DeleteDeploymentsResponse{}, nil
}

func serve(t *testing.T, controller *fakeController) string {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	pb.RegisterControllerServiceServer(server, controller)
	go server.Serve(listener) //nolint:errcheck // stopped by the test
	t.Cleanup(server.Stop)
	return listener.Addr().String()
}

func TestDeleteDeployments(t *testing.T) {
	controller := &fakeController{}
	if err := DeleteDeployments(context.Background(), serve(t, controller), "c1", "c2"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(controller.deleted, []string{"c1", "c2"}) {
		t.Fatalf("deleted %v", controller.deleted)
	}
}

func TestDeleteDeploymentsStopsAtAFailure(t *testing.T) {
	controller := &fakeController{failOn: "c2"}
	err := DeleteDeployments(context.Background(), serve(t, controller), "c1", "c2", "c3")
	if status.Code(err) != codes.Internal || !slices.Equal(controller.deleted, []string{"c1"}) {
		t.Fatalf("got %v after deleting %v", err, controller.deleted)
	}
}

func TestDeleteDeploymentsWithoutChannelsDoesNotCallTheController(t *testing.T) {
	if err := DeleteDeployments(context.Background(), "127.0.0.1:1"); err != nil {
		t.Fatal(err)
	}
}

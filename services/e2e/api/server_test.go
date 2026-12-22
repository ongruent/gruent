package api

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

func TestTestRunnerRPCsAreRegistered(t *testing.T) {
	listener := bufconn.Listen(1024 * 1024)
	server := New(nil, 1000)
	serveErrors := make(chan error, 1)
	go func() { serveErrors <- server.Serve(listener) }()
	t.Cleanup(func() {
		server.Stop()
		<-serveErrors
	})

	connection, err := grpc.NewClient(
		"passthrough:///bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return listener.Dial()
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	client := testrunner.NewTestRunnerServiceClient(connection)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	calls := []func() error{
		func() error { _, err := client.StartRun(ctx, &testrunner.StartRunRequest{}); return err },
		func() error { _, err := client.GetRun(ctx, &testrunner.GetRunRequest{}); return err },
		func() error { _, err := client.CancelRun(ctx, &testrunner.CancelRunRequest{}); return err },
	}
	for index, call := range calls {
		if code := status.Code(call()); code != codes.Unimplemented {
			t.Errorf("RPC %d returned %s; want Unimplemented", index, code)
		}
	}
}

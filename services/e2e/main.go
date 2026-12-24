package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ongruent/gruent/libs/legacy/engine/environment"
	"github.com/ongruent/gruent/libs/legacy/engine/observability"
	controller "github.com/ongruent/gruent/libs/protocols/controller"
	"github.com/ongruent/gruent/libs/telemetry"
	"github.com/ongruent/gruent/services/e2e/api"
	"github.com/ongruent/gruent/services/e2e/config"
	"github.com/ongruent/gruent/services/e2e/internal/execution"
	"github.com/ongruent/gruent/services/e2e/internal/reporting"
	"github.com/rs/zerolog"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	if err := run(); err != nil {
		panic(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	environment := environment.GetFromEnvVar()
	configuration, err := config.Load(ctx, environment)
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}
	zerolog.SetGlobalLevel(observability.LogLevel(configuration.LogLevel).Level())

	observability, err := telemetry.InitObservability(telemetry.InitConfig{
		ServiceName:           "e2e",
		OtelCollectorEndpoint: configuration.OtelCollectorEndpoint,
		Environment:           environment,
	})
	if err != nil {
		return fmt.Errorf("setup observability: %w", err)
	}
	defer observability.Shutdown()

	controllerConnection, err := grpc.NewClient(
		configuration.ControllerGRPCServerURL,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return fmt.Errorf("create controller gRPC client: %w", err)
	}
	defer controllerConnection.Close()

	controllerClient := controller.NewControllerServiceClient(controllerConnection)
	executor, err := execution.New(controllerClient, configuration.HTTPAPIBaseURL, configuration.MaxConcurrentRuns)
	if err != nil {
		return fmt.Errorf("construct input executor: %w", err)
	}
	reporter, err := reporting.NewMinIOReporter(ctx, reporting.MinIOConfig{
		Endpoint:        configuration.ArtifactStorageEndpoint,
		AccessKeyID:     configuration.ArtifactStorageAccessKeyID,
		SecretAccessKey: configuration.ArtifactStorageSecretAccessKey,
		Bucket:          configuration.ArtifactStorageBucket,
		Region:          configuration.ArtifactStorageRegion,
		UseSSL:          configuration.ArtifactStorageUseSSL,
	})
	if err != nil {
		return fmt.Errorf("construct report store: %w", err)
	}
	server, err := api.New(
		controllerClient, configuration.MaxTotalInputs,
		configuration.MaxConcurrentRuns, executor, reporter,
	)
	if err != nil {
		return fmt.Errorf("construct test-runner API: %w", err)
	}
	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", configuration.ServerPort))
	if err != nil {
		return fmt.Errorf("listen on port %d: %w", configuration.ServerPort, err)
	}
	defer listener.Close()

	serveErrors := make(chan error, 1)
	go func() {
		serveErrors <- server.Serve(listener)
	}()
	fmt.Printf("Starting E2E test service on port %d...\n", configuration.ServerPort)

	select {
	case err := <-serveErrors:
		return fmt.Errorf("serve gRPC: %w", err)
	case <-ctx.Done():
	}

	stopped := make(chan struct{})
	go func() {
		server.GracefulStop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		server.Stop()
	}
	return nil
}

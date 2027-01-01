package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/ongruent/gruent/libs/engine/routing"
	"github.com/ongruent/gruent/libs/engine/workers"

	"github.com/ongruent/gruent/libs/telemetry"
	"github.com/ongruent/gruent/services/controller/api"
	"github.com/ongruent/gruent/services/controller/config"
	"github.com/ongruent/gruent/services/controller/internal/artifactstore"
	"github.com/ongruent/gruent/services/controller/internal/deployments"
	"github.com/ongruent/gruent/services/controller/internal/plan"
	"github.com/ongruent/gruent/services/controller/internal/runtimes"
	sqlcService "github.com/ongruent/gruent/services/controller/internal/sqlc"
)

func main() {
	observability, err := telemetry.InitObservability(telemetry.InitConfig{
		ServiceName:           "controller",
		OtelCollectorEndpoint: config.EnvConf.OtelCollectorEndpoint,
		Environment:           config.Env,
	})
	if err != nil {
		panic(fmt.Errorf("failed to setup observability: %v", err))
	}
	defer observability.Shutdown()

	limits := sandboxLimits()
	if err := limits.Validate(); err != nil {
		panic(fmt.Errorf("invalid sandbox limits: %v", err))
	}

	sessionPolicy := sandboxSessionPolicy()
	if err := sessionPolicy.Validate(); err != nil {
		panic(fmt.Errorf("invalid sandbox time limits: %v", err))
	}

	channels := &deployments.PostgresChannels{Queries: sqlcService.Queries}
	store := &deployments.PostgresStore{Pool: sqlcService.Pool}
	service := &deployments.Service{
		Channels:  channels,
		Resolver:  channels,
		Artifacts: artifactstore.Store,
		Signer:    artifactstore.Signer,
		Store:     store,
		Sessions:  store,

		SandboxLimits: limits,
		SessionPolicy: sessionPolicy,
	}

	service.Runtimes = runtimeDeployer()
	if config.EnvConf.NatsURL != "" {
		connection, err := subscribeObservations(service, config.EnvConf.NatsURL)
		if err != nil {
			panic(fmt.Errorf("failed to subscribe to runtime observations: %v", err))
		}
		defer connection.Close()
		service.Requester = natsRequester{connection}
	} else {
		fmt.Println("NATS_URL is not set: runtime observations are not recorded and sandboxes can't run")
	}
	if service.Runtimes != nil {
		// Started after the subscription, so that a sandbox that just got ready isn't failed for being late.
		go service.RunSessions(context.Background(), sessionInterval)
	}

	server := api.New(service)
	fmt.Printf("Starting controller server on port %d...\n", config.EnvConf.ControllerServerPort)
	server.Listen(config.EnvConf.ControllerServerPort)
}

// sessionInterval is how often sandbox sessions are checked, and so how late they can expire.
const sessionInterval = 5 * time.Second

// sandboxSessionPolicy returns the configured time limits of sandbox sessions.
func sandboxSessionPolicy() deployments.SessionPolicy {
	policy := deployments.DefaultSessionPolicy()
	if seconds := config.EnvConf.SandboxSessionSeconds; seconds != nil {
		policy.Duration = time.Duration(*seconds) * time.Second
	}
	if seconds := config.EnvConf.SandboxStartTimeoutSeconds; seconds != nil {
		policy.StartTimeout = time.Duration(*seconds) * time.Second
	}
	return policy
}

// sandboxLimits returns the configured limits of sandbox deployments.
func sandboxLimits() plan.SandboxLimits {
	conf := config.EnvConf
	return plan.SandboxLimits{
		MemoryMiB:               conf.SandboxMaxMemoryMiB,
		CPUMillis:               conf.SandboxMaxCPUMillis,
		MaxConcurrentExecutions: conf.SandboxMaxConcurrentExecutions,
		MaxQueuedExecutions:     conf.SandboxMaxQueuedExecutions,
		MaxTriggersPerMinute:    conf.SandboxMaxTriggersPerMinute,
	}
}

// runtimeDeployer returns the Kubernetes deployer of runtime workers, or nil if no cluster is configured.
func runtimeDeployer() deployments.Runtimes {
	kube, err := runtimes.NewKubeClient(os.Getenv("KUBECONFIG"))
	if err != nil {
		fmt.Printf("Runtime workers are not deployed: %v\n", err)
		return nil
	}
	conf := config.EnvConf
	storageEndpoint := conf.RuntimeArtifactStorageEndpoint
	if storageEndpoint == "" {
		storageEndpoint = conf.ArtifactStorageEndpoint
	}
	deployer := &runtimes.Deployer{
		Kube: kube,
		Config: runtimes.Config{
			Namespace:       valueOr(conf.RuntimeNamespace, "gruent-runtime"),
			Image:           valueOr(conf.RuntimeImage, "gruent-runtime:local"),
			ImagePullPolicy: conf.RuntimeImagePullPolicy,
			Storage: runtimes.Storage{
				Endpoint:        storageEndpoint,
				Bucket:          conf.ArtifactStorageBucket,
				Region:          conf.ArtifactStorageRegion,
				AccessKeyID:     conf.ArtifactStorageAccessKeyID,
				SecretAccessKey: conf.ArtifactStorageSecretAccessKey,
				UseSSL:          conf.ArtifactStorageUseSSL,
			},
			Vault: runtimes.Vault{
				Address:  conf.RuntimeVaultAddress,
				Username: conf.RuntimeVaultUsername,
				Password: conf.RuntimeVaultPassword,
			},
			Sandbox:                 sandboxRestrictions(conf),
			SigningKeyring:          artifactstore.Signer.KeyID() + "=" + artifactstore.Signer.PublicKey(),
			NATSURL:                 conf.RuntimeNatsURL,
			OtelEndpoint:            conf.RuntimeOtelCollectorEndpoint,
			Environment:             string(config.Env),
			OverheadMiB:             256,
			TerminationGraceSeconds: 45,
		},
	}
	fmt.Printf("Deploying runtime workers to %s (namespace %s, image %s)\n", kube.Server, deployer.Config.Namespace, deployer.Config.Image)
	return deployer
}

// sandboxRestrictions returns the configured restrictions of sandbox workers. Invalid settings stop the
// controller, so that sandboxes never run with fewer restrictions than intended.
func sandboxRestrictions(conf *config.EnvConfig) runtimes.Sandbox {
	var sandbox runtimes.Sandbox
	if conf.RuntimeSandboxVaultRole != "" {
		if conf.RuntimeVaultAddress == "" {
			panic(errors.New("RUNTIME_SANDBOX_VAULT_ROLE needs RUNTIME_VAULT_ADDRESS"))
		}
		tokens, err := runtimes.NewVaultSpaceTokens(valueOr(conf.VaultAddress, conf.RuntimeVaultAddress), conf.VaultUsername, conf.VaultPassword, conf.RuntimeSandboxVaultRole)
		if err != nil {
			panic(fmt.Errorf("invalid sandbox secret access: %v", err))
		}
		sandbox.Tokens = tokens
	} else if conf.RuntimeVaultAddress != "" {
		fmt.Println("RUNTIME_SANDBOX_VAULT_ROLE is not set: sandboxes can read the secrets of every space")
	}
	if conf.RuntimeSandboxNetworkPolicy {
		network, err := runtimes.ParseSandboxNetwork(conf.RuntimeSandboxAllowedEgress, conf.RuntimeSandboxDeniedCIDRs)
		if err != nil {
			panic(fmt.Errorf("invalid sandbox network access: %v", err))
		}
		sandbox.Network = network
	} else {
		fmt.Println("RUNTIME_SANDBOX_NETWORK_POLICY is not enabled: the network access of sandboxes is not restricted")
	}
	return sandbox
}

// subscribeObservations records the observations that runtime workers publish.
func subscribeObservations(service *deployments.Service, url string) (*nats.Conn, error) {
	connection, err := nats.Connect(url, nats.Name("controller"), nats.MaxReconnects(-1))
	if err != nil {
		return nil, err
	}
	_, err = connection.QueueSubscribe(workers.ObservationSubjects, "controller", func(message *nats.Msg) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		state, err := service.HandleObservation(ctx, message.Data)
		if err != nil {
			fmt.Printf("Could not record runtime observation on %s: %v\n", message.Subject, err)
			return
		}
		fmt.Printf("Channel %s (%s deployment %s) observed %s at version %s\n", state.ChannelID, state.Environment, state.ID, state.ObservedStatus, state.ObservedVersion)
	})
	if err != nil {
		connection.Close()
		return nil, err
	}
	return connection, nil
}

// natsRequester invokes runtime workers with NATS request/reply.
type natsRequester struct {
	connection *nats.Conn
}

// Request implements routing.Requester.
func (r natsRequester) Request(ctx context.Context, subject string, data []byte) ([]byte, error) {
	// While disconnected, the client would buffer the message and deliver it at an arbitrary later time.
	if !r.connection.IsConnected() {
		return nil, nats.ErrDisconnected
	}
	message, err := r.connection.RequestWithContext(ctx, subject, data)
	if errors.Is(err, nats.ErrNoResponders) {
		return nil, fmt.Errorf("request %s: %w", subject, routing.ErrNoResponders)
	}
	if err != nil {
		return nil, fmt.Errorf("request %s: %w", subject, err)
	}
	return message.Data, nil
}

func valueOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

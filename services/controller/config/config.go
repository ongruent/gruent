package config

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	sqlcdb "github.com/ongruent/gruent/db/sqlc"
	"github.com/ongruent/gruent/libs/engine/signing"
	"github.com/ongruent/gruent/libs/legacy/engine/environment"
	"github.com/ongruent/gruent/libs/legacy/engine/observability"
	"github.com/ongruent/gruent/services/controller/internal/artifacts"
	"github.com/ongruent/gruent/services/controller/internal/artifactstore"
	sqlcService "github.com/ongruent/gruent/services/controller/internal/sqlc"
	"github.com/rs/zerolog"
)

// Build time variables
const (
	BuildVersion = "{{BUILD_VERSION}}"
	BuildCommit  = "{{BUILD_COMMIT}}"
	BuildDirty   = "{{BUILD_DIRTY}}"
	BuildTime    = "{{BUILD_TIME}}"
	BuildCreator = "{{BUILD_CREATOR}}"
)

// Global app config
var Env environment.Env
var EnvConf *EnvConfig

// EnvConfig is the configuration we get from the environment variables
type EnvConfig struct {
	// Logging
	LogLevel string `env:"LOG_LEVEL"`

	// Controller grpc server port
	ControllerServerPort int `env:"CONTROLLER_SERVER_PORT,required"`

	// Database
	DatabaseUrl string `env:"DATABASE_URL,required"`

	// Observability
	OtelCollectorEndpoint string `env:"OTEL_COLLECTOR_ENDPOINT"`

	// Artifact storage (S3-compatible)
	ArtifactStorageEndpoint        string `env:"ARTIFACT_STORAGE_ENDPOINT"`
	ArtifactStorageAccessKeyID     string `env:"ARTIFACT_STORAGE_ACCESS_KEY_ID"`
	ArtifactStorageSecretAccessKey string `env:"ARTIFACT_STORAGE_SECRET_ACCESS_KEY"`
	ArtifactStorageBucket          string `env:"ARTIFACT_STORAGE_BUCKET"`
	ArtifactStorageRegion          string `env:"ARTIFACT_STORAGE_REGION"`
	ArtifactStorageUseSSL          bool   `env:"ARTIFACT_STORAGE_USE_SSL"`

	// Artifact signing: an Ed25519 seed (base64) and the ID consumers know its public key by
	ArtifactSigningKeyID      string `env:"ARTIFACT_SIGNING_KEY_ID"`
	ArtifactSigningPrivateKey string `env:"ARTIFACT_SIGNING_PRIVATE_KEY"`

	// Runtime workers (see internal/runtimes). Without a kubeconfig or an in-cluster service account,
	// publishing prepares artifacts but deploys nothing.
	RuntimeNamespace       string `env:"RUNTIME_NAMESPACE"`
	RuntimeImage           string `env:"RUNTIME_IMAGE"`
	RuntimeImagePullPolicy string `env:"RUNTIME_IMAGE_PULL_POLICY"`
	// Addresses as seen from runtime workers
	RuntimeNatsURL                 string `env:"RUNTIME_NATS_URL"`
	RuntimeOtelCollectorEndpoint   string `env:"RUNTIME_OTEL_COLLECTOR_ENDPOINT"`
	RuntimeArtifactStorageEndpoint string `env:"RUNTIME_ARTIFACT_STORAGE_ENDPOINT"`
	// Vault, from which runtime workers resolve connection secrets
	RuntimeVaultAddress  string `env:"RUNTIME_VAULT_ADDRESS"`
	RuntimeVaultUsername string `env:"RUNTIME_VAULT_USERNAME"`
	RuntimeVaultPassword string `env:"RUNTIME_VAULT_PASSWORD"`
	// Restricted secret access of sandboxes: the token role, and the controller's own Vault login to create
	// tokens with it. The address defaults to RUNTIME_VAULT_ADDRESS.
	RuntimeSandboxVaultRole string `env:"RUNTIME_SANDBOX_VAULT_ROLE"`
	VaultAddress            string `env:"VAULT_ADDRESS"`
	VaultUsername           string `env:"CONTROLLER_VAULT_USERNAME"`
	VaultPassword           string `env:"CONTROLLER_VAULT_PASSWORD"`
	// Restricted network access of sandboxes (see runtimes.ParseSandboxNetwork)
	RuntimeSandboxNetworkPolicy bool   `env:"RUNTIME_SANDBOX_NETWORK_POLICY"`
	RuntimeSandboxAllowedEgress string `env:"RUNTIME_SANDBOX_ALLOWED_EGRESS"`
	RuntimeSandboxDeniedCIDRs   string `env:"RUNTIME_SANDBOX_DENIED_CIDRS"`

	// Limits of sandbox deployments (see plan.SandboxLimits). An unset limit is off.
	SandboxMaxMemoryMiB            *int `env:"SANDBOX_MAX_MEMORY_MIB"`
	SandboxMaxCPUMillis            *int `env:"SANDBOX_MAX_CPU_MILLIS"`
	SandboxMaxConcurrentExecutions *int `env:"SANDBOX_MAX_CONCURRENT_EXECUTIONS"`
	SandboxMaxQueuedExecutions     *int `env:"SANDBOX_MAX_QUEUED_EXECUTIONS"`
	SandboxMaxTriggersPerMinute    *int `env:"SANDBOX_MAX_TRIGGERS_PER_MINUTE"`
	// Time limits of sandbox sessions (see deployments.SessionPolicy). A session duration of 0 is no limit.
	SandboxSessionSeconds      *int `env:"SANDBOX_SESSION_SECONDS"`
	SandboxStartTimeoutSeconds *int `env:"SANDBOX_START_TIMEOUT_SECONDS"`

	// NATS, for runtime observations and manual timer triggers
	NatsURL string `env:"NATS_URL"`

	// Redis
	RedisHost     string `env:"REDIS_HOST"`
	RedisPort     int    `env:"REDIS_PORT"`
	RedisUsername string `env:"REDIS_USERNAME"`
	RedisPassword string `env:"REDIS_PASSWORD"`
}

func init() {
	Env = environment.GetFromEnvVar()
	EnvConf = load(Env)
}

func load(env environment.Env) *EnvConfig {
	if env != environment.Development && env != environment.Production {
		panic(fmt.Sprintf("Unknown or empty environment env var: %v", env))
	}

	envConfig := &EnvConfig{}
	if err := environment.Load(envConfig); err != nil {
		panic(fmt.Sprintf("Invalid environment variables:\n%v", err))
	}

	// Print the info banner only for the main process, since fiber http framework
	// spawns multiple processes if prefork is enabled
	if os.Getppid() <= 1 {
		info := environment.BuildInfo{
			ServiceName: "Controller",
			Version:     BuildVersion,
			LogLevel:    envConfig.LogLevel,
			CommitHash:  BuildCommit,
			BuildTime:   BuildTime,
			Dirty:       BuildDirty,
			Creator:     BuildCreator,
			ExtraFields: map[string]any{
				"Server Port": envConfig.ControllerServerPort,
			},
		}
		fmt.Println(environment.PrintInfoBanner(info))
	}

	// Initialize the DB client
	err := initDbClient(envConfig.DatabaseUrl)
	if err != nil {
		panic(fmt.Sprintf("Error initializing database client: %v", err))
	}

	// Initialize the artifact storage client
	err = initArtifactStore(envConfig)
	if err != nil {
		panic(fmt.Sprintf("Error initializing artifact storage: %v", err))
	}

	// Initialize the artifact signer
	err = initArtifactSigner(envConfig.ArtifactSigningKeyID, envConfig.ArtifactSigningPrivateKey)
	if err != nil {
		panic(fmt.Sprintf("Error initializing artifact signing: %v", err))
	}

	// Setup logging
	zerolog.SetGlobalLevel(observability.LogLevel(envConfig.LogLevel).Level())

	return envConfig
}

func initDbClient(databaseUrl string) error {
	// TODO: replace deprecated prisma mock with sqlc mock
	// // If running 'nx test', use a default mock client
	// environment := os.Getenv("ENVIRONMENT")
	// if environment == "test" {
	// 	client, _, _ := db.NewMock()
	// 	sqlcService.Client = client
	// 	return nil
	// }

	// Connect
	pool, err := pgxpool.New(context.Background(), databaseUrl)
	if err != nil {
		return fmt.Errorf("could not create pgx pool: %s", err)
	}

	sqlcService.Pool = pool
	sqlcService.Queries = sqlcdb.New(pool)
	return nil
}

func initArtifactStore(envConfig *EnvConfig) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	store, err := artifacts.NewS3Store(ctx, artifacts.S3Config{
		Endpoint:        envConfig.ArtifactStorageEndpoint,
		AccessKeyID:     envConfig.ArtifactStorageAccessKeyID,
		SecretAccessKey: envConfig.ArtifactStorageSecretAccessKey,
		Bucket:          envConfig.ArtifactStorageBucket,
		Region:          envConfig.ArtifactStorageRegion,
		UseSSL:          envConfig.ArtifactStorageUseSSL,
	})
	if err != nil {
		return err
	}

	artifactstore.Store = store
	return nil
}

func initArtifactSigner(keyID string, privateKey string) error {
	signer, err := signing.NewSigner(keyID, privateKey)
	if err != nil {
		return err
	}

	fmt.Printf("Signing artifacts with key %s (public key %s)\n", signer.KeyID(), signer.PublicKey())
	artifactstore.Signer = signer
	return nil
}

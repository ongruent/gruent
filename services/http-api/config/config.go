package config

import (
	"context"
	"fmt"
	"os"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	sqlcdb "github.com/ongruent/gruent/db/sqlc"
	"github.com/ongruent/gruent/libs/legacy/engine/environment"
	"github.com/ongruent/gruent/libs/legacy/engine/observability"
	"github.com/ongruent/gruent/libs/secrets"
	clickhouseService "github.com/ongruent/gruent/services/http-api/services/clickhouse"
	gruentSmtp "github.com/ongruent/gruent/services/http-api/services/smtp"
	sqlcService "github.com/ongruent/gruent/services/http-api/services/sqlc"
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

// SecretsClient stores user-defined secrets and certificates in Vault
var SecretsClient secrets.SecretsClient

// EnvConfig is the configuration we get from the environment variables
type EnvConfig struct {
	// Logging
	LogLevel string `env:"LOG_LEVEL"`

	// API server port
	ApiPort int `env:"API_SERVER_PORT,required"`

	// Controller gRPC end point
	ControllerGrpcServiceUrl string `env:"CONTROLLER_GRPC_SERVER_URL,required"`
	// Optional E2E test service. Empty leaves channel testing disabled.
	E2EGrpcServiceUrl string `env:"E2E_GRPC_SERVER_URL"`
	// Maximum planned inputs accepted by the API for one channel test run.
	E2EMaxTotalInputs int `env:"E2E_MAX_TOTAL_INPUTS"`

	// Database
	DatabaseUrl string `env:"DATABASE_URL,required"`
	JwtSecret   string `env:"JWT_SECRET,required"`

	// Vault, which stores user-defined secrets and certificates. The username and password are only used in
	// development.
	VaultAddress  string `env:"VAULT_ADDRESS,required"`
	VaultUsername string `env:"API_VAULT_USERNAME"`
	VaultPassword string `env:"API_VAULT_PASSWORD"`

	// Observability
	OtelCollectorEndpoint string `env:"OTEL_COLLECTOR_ENDPOINT"`

	// Clickhouse
	ClickhouseHost     string `env:"CLICKHOUSE_HOST"`
	ClickhousePort     int    `env:"CLICKHOUSE_PORT"`
	ClickhouseUsername string `env:"CLICKHOUSE_USERNAME"`
	ClickhousePassword string `env:"CLICKHOUSE_PASSWORD"`
	ClickhouseDatabase string `env:"CLICKHOUSE_DATABASE"`

	// Redis
	RedisHost     string `env:"REDIS_HOST"`
	RedisPort     int    `env:"REDIS_PORT"`
	RedisUsername string `env:"REDIS_USERNAME"`
	RedisPassword string `env:"REDIS_PASSWORD"`

	// HTTP trigger ingress (services/ingress): NATS for invoking runtime workers, read access to the
	// artifact storage that holds the routing table, and the controller's artifact signing public keys
	// (`<key ID>=<base64 public key>`, comma-separated). The ingress is disabled when these are unset.
	NatsUrl                        string `env:"NATS_URL"`
	ArtifactStorageEndpoint        string `env:"ARTIFACT_STORAGE_ENDPOINT"`
	ArtifactStorageAccessKeyID     string `env:"ARTIFACT_STORAGE_ACCESS_KEY_ID"`
	ArtifactStorageSecretAccessKey string `env:"ARTIFACT_STORAGE_SECRET_ACCESS_KEY"`
	ArtifactStorageBucket          string `env:"ARTIFACT_STORAGE_BUCKET"`
	ArtifactStorageRegion          string `env:"ARTIFACT_STORAGE_REGION"`
	ArtifactStorageUseSSL          bool   `env:"ARTIFACT_STORAGE_USE_SSL"`
	ArtifactSigningKeyring         string `env:"ARTIFACT_SIGNING_KEYRING"`

	// SMTP
	SmtpHost     string `env:"SMTP_HOST"`
	SmtpPort     int    `env:"SMTP_PORT"`
	SmtpUser     string `env:"SMTP_USER"`
	SmtpPassword string `env:"SMTP_PASSWORD"`
}

func init() {
	Env = environment.GetFromEnvVar()
	EnvConf = load(Env)
}

func load(env environment.Env) *EnvConfig {
	if env == environment.Test {
		return &EnvConfig{
			JwtSecret:         "super-secret-jwt-token-with-at-least-32-characters-long",
			E2EMaxTotalInputs: 10000,
		}
	}
	if env != environment.Development && env != environment.Production {
		panic(fmt.Sprintf("Unknown or empty environment env var: %v", env))
	}

	envConfig := &EnvConfig{}
	if err := environment.Load(envConfig); err != nil {
		panic(fmt.Sprintf("Invalid environment variables:\n%v", err))
	}

	// Initialize the client for user-defined secrets and certificates
	err := initSecretsClient(env, envConfig)
	if err != nil {
		panic(fmt.Sprintf("Could not connect to Vault, %v", err))
	}

	// Print the info banner only for the main process, since fiber http framework
	// spawns multiple processes if prefork is enabled
	if os.Getppid() <= 1 {
		info := environment.BuildInfo{
			ServiceName: "HTTP API",
			Version:     BuildVersion,
			LogLevel:    envConfig.LogLevel,
			CommitHash:  BuildCommit,
			BuildTime:   BuildTime,
			Dirty:       BuildDirty,
			Creator:     BuildCreator,
			ExtraFields: map[string]any{
				"Vault Address": envConfig.VaultAddress,
				"API Port":      envConfig.ApiPort,
			},
		}
		fmt.Println(environment.PrintInfoBanner(info))
	}

	// Initialize the DB client
	fmt.Printf("Initializing database client with URL: %s\n", envConfig.DatabaseUrl)
	err = initDbClient(envConfig.DatabaseUrl)
	if err != nil {
		panic(fmt.Sprintf("Error initializing database client: %v", err))
	}

	// Initialize the Clickhouse client
	err = initClickhouseClient(envConfig.ClickhouseHost, envConfig.ClickhousePort, envConfig.ClickhouseUsername, envConfig.ClickhousePassword, envConfig.ClickhouseDatabase)
	if err != nil {
		panic(fmt.Sprintf("Error initializing Clickhouse client: %v", err))
	}

	// Initialize the SMTP client
	err = initSmtpClient(envConfig.SmtpHost, envConfig.SmtpPort, envConfig.SmtpUser, envConfig.SmtpPassword)
	if err != nil {
		panic(fmt.Sprintf("Error initializing SMTP client: %v", err))
	}

	// Setup logging
	zerolog.SetGlobalLevel(observability.LogLevel(envConfig.LogLevel).Level())

	return envConfig
}

func initSecretsClient(env environment.Env, envConfig *EnvConfig) error {
	// In a development setup, we use the UserPass auth method to authenticate with Vault, and get a token that
	// way. This token is valid for the duration of the app.
	username, password, tokenFilePath := envConfig.VaultUsername, envConfig.VaultPassword, ""
	if env == environment.Production {
		// In a production setup, Vault is setup to "inject" a token into the container this application is
		// running on, so we don't need to authenticate
		username, password, tokenFilePath = "", "", secrets.VaultTokenFilePath
	}

	client, err := secrets.NewClient(envConfig.VaultAddress, username, password, tokenFilePath)
	if err != nil {
		return err
	}

	SecretsClient = client
	return nil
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

func initClickhouseClient(databaseHost string, databasePort int, databaseUsername string, databasePassword string, databaseName string) error {
	// TODO: mock clickhouse connection
	// If running 'nx test', use a default mock client
	// environment := os.Getenv("ENVIRONMENT")
	// if environment == "test" {
	// 	client, _, _ := db.NewMock()
	// 	appsecrets.Client = client
	// 	return nil
	// }

	// Connect to ClickHouse
	conn, err := clickhouse.Open(&clickhouse.Options{
		Addr:     []string{fmt.Sprintf("%s:%d", databaseHost, databasePort)},
		Protocol: clickhouse.Native,
		Auth: clickhouse.Auth{
			Database: databaseName,
			Username: databaseUsername,
			Password: databasePassword,
		},
		MaxOpenConns: 10,
		MaxIdleConns: 10,
	})
	if err != nil {
		return fmt.Errorf("error connecting to ClickHouse: %s", err)
	}
	defer conn.Close()

	clickhouseService.Conn = conn
	return nil
}

func initSmtpClient(smtpHost string, smtpPort int, smtpUser string, smtpPassword string) error {
	environment := os.Getenv("ENVIRONMENT")
	if environment == "test" {
		smtpClient := gruentSmtp.NewMockSmtpClient()
		gruentSmtp.SmtpClient = smtpClient
		return nil
	}

	if environment == "development" || environment == "local" {
		smtpClient := gruentSmtp.NewSmtpClient(smtpHost, smtpPort, nil, nil)
		gruentSmtp.SmtpClient = smtpClient
		return nil
	}

	smtpClient := gruentSmtp.NewSmtpClient(smtpHost, smtpPort, &smtpUser, &smtpPassword)
	gruentSmtp.SmtpClient = smtpClient
	return nil
}

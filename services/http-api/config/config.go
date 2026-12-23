package config

import (
	"context"
	"fmt"
	"os"
	"strings"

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
	"github.com/spf13/viper"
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
var VaultConf *VaultConfig
var SecretsClient secrets.SecretsClient

// EnvConfig is the configuration we get from the environment variables
type EnvConfig struct {
	ApiVaultUsername string `mapstructure:"API_VAULT_USERNAME"`
	ApiVaultPassword string `mapstructure:"API_VAULT_PASSWORD"`
}

// VaultConfig is the configuration we get from the Vault secrets
type VaultConfig struct {
	// Logging
	LogLevel string `mapstructure:"LOG_LEVEL"`

	// API server port
	ApiPort int `mapstructure:"API_SERVER_PORT"`

	// Controller gRPC end point
	ControllerGrpcServiceUrl string `mapstructure:"CONTROLLER_GRPC_SERVER_URL"`
	// Optional E2E test service. Empty leaves channel testing disabled.
	E2EGrpcServiceUrl string `mapstructure:"E2E_GRPC_SERVER_URL"`
	// Maximum planned inputs accepted by the API for one channel test run.
	E2EMaxTotalInputs int `mapstructure:"E2E_MAX_TOTAL_INPUTS"`

	// Database
	DatabaseUrl string `mapstructure:"DATABASE_URL"`
	JwtSecret   string `mapstructure:"JWT_SECRET"`

	// Observability
	OtelCollectorEndpoint string `mapstructure:"OTEL_COLLECTOR_ENDPOINT"`

	// Clickhouse
	ClickhouseHost     string `mapstructure:"CLICKHOUSE_HOST"`
	ClickhousePort     int    `mapstructure:"CLICKHOUSE_PORT"`
	ClickhouseUsername string `mapstructure:"CLICKHOUSE_USERNAME"`
	ClickhousePassword string `mapstructure:"CLICKHOUSE_PASSWORD"`
	ClickhouseDatabase string `mapstructure:"CLICKHOUSE_DATABASE"`

	// Redis
	RedisHost     string `mapstructure:"REDIS_HOST"`
	RedisPort     int    `mapstructure:"REDIS_PORT"`
	RedisUsername string `mapstructure:"REDIS_USERNAME"`
	RedisPassword string `mapstructure:"REDIS_PASSWORD"`

	// HTTP trigger ingress (services/ingress): NATS for invoking runtime workers, read access to the
	// artifact storage that holds the routing table, and the controller's artifact signing public keys
	// (`<key ID>=<base64 public key>`, comma-separated). The ingress is disabled when these are unset.
	NatsUrl                        string `mapstructure:"NATS_URL"`
	ArtifactStorageEndpoint        string `mapstructure:"ARTIFACT_STORAGE_ENDPOINT"`
	ArtifactStorageAccessKeyID     string `mapstructure:"ARTIFACT_STORAGE_ACCESS_KEY_ID"`
	ArtifactStorageSecretAccessKey string `mapstructure:"ARTIFACT_STORAGE_SECRET_ACCESS_KEY"`
	ArtifactStorageBucket          string `mapstructure:"ARTIFACT_STORAGE_BUCKET"`
	ArtifactStorageRegion          string `mapstructure:"ARTIFACT_STORAGE_REGION"`
	ArtifactStorageUseSSL          bool   `mapstructure:"ARTIFACT_STORAGE_USE_SSL"`
	ArtifactSigningKeyring         string `mapstructure:"ARTIFACT_SIGNING_KEYRING"`

	// SMTP
	SmtpHost     string `mapstructure:"SMTP_HOST"`
	SmtpPort     int    `mapstructure:"SMTP_PORT"`
	SmtpUser     string `mapstructure:"SMTP_USER"`
	SmtpPassword string `mapstructure:"SMTP_PASSWORD"`
}

func init() {
	Env = environment.GetFromEnvVar()
	EnvConf, VaultConf = load(Env)
}

func load(env environment.Env) (envConfig *EnvConfig, vaultConfig *VaultConfig) {
	var err error

	viper.SetConfigType("env")
	viper.AutomaticEnv()

	// Vault address from the environment variables
	vaultAddress := os.Getenv("VAULT_ADDRESS")

	if env == environment.Test {
		VaultConf = &VaultConfig{
			JwtSecret:         "super-secret-jwt-token-with-at-least-32-characters-long",
			E2EMaxTotalInputs: 10000,
		}
		return
	} else if env == environment.Development {
		viper.BindEnv("API_VAULT_USERNAME")
		viper.BindEnv("API_VAULT_PASSWORD")

		// Put the read config into our app config struct
		if err := viper.Unmarshal(&envConfig); err != nil {
			panic(err)
		}

		// In a local setup, we use UserPass auth method to authenticate
		// with vault, and get a token that way. This token is valid for the
		// duration of the app
		SecretsClient, err = secrets.NewClient(vaultAddress, envConfig.ApiVaultUsername, envConfig.ApiVaultPassword, "")
		if err != nil {
			panic(fmt.Sprintf("Could not connect to Vault, %v", err))
		}
	} else if env == environment.Production {
		// In a production setup, Vault is setup to "inject" a token into
		// the container this application is running on, so we don't need
		// to authenticate
		SecretsClient, err = secrets.NewClient(vaultAddress, "", "", secrets.VaultTokenFilePath)
		if err != nil {
			panic(fmt.Sprintf("Could not connect to Vault, %v", err))
		}
	} else {
		panic(fmt.Sprintf("Unknown or empty environment env var: %v", env))
	}

	// Load secrets from Vault into the VaultConfig struct
	vaultConfig, err = loadVaultSecrets()
	if err != nil {
		panic(fmt.Sprintf("Error loading Vault secrets: %v", err))
	}

	// Print the info banner only for the main process, since fiber http framework
	// spawns multiple processes if prefork is enabled
	if os.Getppid() <= 1 {
		info := environment.BuildInfo{
			ServiceName: "HTTP API",
			Version:     BuildVersion,
			LogLevel:    vaultConfig.LogLevel,
			CommitHash:  BuildCommit,
			BuildTime:   BuildTime,
			Dirty:       BuildDirty,
			Creator:     BuildCreator,
			ExtraFields: map[string]any{
				"Vault Address": vaultAddress,
				"API Port":      vaultConfig.ApiPort,
			},
		}
		fmt.Println(environment.PrintInfoBanner(info))
	}

	// If we are running in a development environment, we need to set the engine grpc server url to the local address.
	// This is because the orchestrator is running in the same container as the http-api.
	//
	// In all other environments, the orchestrator is running in a different container,
	// so we don't need to do this.
	if env == environment.Development {
		// Strip the port from the engine grpc server url
		controllerGrpcServerUrl := strings.Split(vaultConfig.ControllerGrpcServiceUrl, ":")
		vaultConfig.ControllerGrpcServiceUrl = fmt.Sprintf("127.0.0.1:%s", controllerGrpcServerUrl[1])
	}

	// Initialize the DB client
	fmt.Printf("Initializing database client with URL: %s\n", vaultConfig.DatabaseUrl)
	err = initDbClient(vaultConfig.DatabaseUrl)
	if err != nil {
		panic(fmt.Sprintf("Error initializing database client: %v", err))
	}

	// Initialize the Clickhouse client
	err = initClickhouseClient(vaultConfig.ClickhouseHost, vaultConfig.ClickhousePort, vaultConfig.ClickhouseUsername, vaultConfig.ClickhousePassword, vaultConfig.ClickhouseDatabase)
	if err != nil {
		panic(fmt.Sprintf("Error initializing Clickhouse client: %v", err))
	}

	// Initialize the SMTP client
	err = initSmtpClient(vaultConfig.SmtpHost, vaultConfig.SmtpPort, vaultConfig.SmtpUser, vaultConfig.SmtpPassword)
	if err != nil {
		panic(fmt.Sprintf("Error initializing SMTP client: %v", err))
	}

	// Setup logging
	zerolog.SetGlobalLevel(observability.LogLevel(vaultConfig.LogLevel).Level())

	return
}

func loadVaultSecrets() (*VaultConfig, error) {
	// Retrieve the secrets from Vault
	secrets, err := SecretsClient.ReadKeyValue(context.Background(), "config/http-api")
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve secrets from Vault: %w", err)
	}

	// Safely assign each value, with a fallback to empty string or handle nil cases
	vaultConfig := &VaultConfig{
		LogLevel:                 SecretsClient.GetStringFromMap(secrets, "LOG_LEVEL"),
		ApiPort:                  SecretsClient.GetIntFromMap(secrets, "API_SERVER_PORT"),
		ControllerGrpcServiceUrl: SecretsClient.GetStringFromMap(secrets, "CONTROLLER_GRPC_SERVER_URL"),
		E2EGrpcServiceUrl:        SecretsClient.GetStringFromMap(secrets, "E2E_GRPC_SERVER_URL"),
		E2EMaxTotalInputs:        SecretsClient.GetIntFromMap(secrets, "E2E_MAX_TOTAL_INPUTS"),
		DatabaseUrl:              SecretsClient.GetStringFromMap(secrets, "DATABASE_URL"),
		JwtSecret:                SecretsClient.GetStringFromMap(secrets, "JWT_SECRET"),
		OtelCollectorEndpoint:    SecretsClient.GetStringFromMap(secrets, "OTEL_COLLECTOR_ENDPOINT"),
		ClickhouseHost:           SecretsClient.GetStringFromMap(secrets, "CLICKHOUSE_HOST"),
		ClickhousePort:           SecretsClient.GetIntFromMap(secrets, "CLICKHOUSE_PORT"),
		ClickhouseUsername:       SecretsClient.GetStringFromMap(secrets, "CLICKHOUSE_USERNAME"),
		ClickhousePassword:       SecretsClient.GetStringFromMap(secrets, "CLICKHOUSE_PASSWORD"),
		ClickhouseDatabase:       SecretsClient.GetStringFromMap(secrets, "CLICKHOUSE_DATABASE"),
		RedisHost:                SecretsClient.GetStringFromMap(secrets, "REDIS_HOST"),
		RedisPort:                SecretsClient.GetIntFromMap(secrets, "REDIS_PORT"),
		RedisUsername:            SecretsClient.GetStringFromMap(secrets, "REDIS_USERNAME"),
		RedisPassword:            SecretsClient.GetStringFromMap(secrets, "REDIS_PASSWORD"),
		SmtpHost:                 SecretsClient.GetStringFromMap(secrets, "SMTP_HOST"),
		SmtpPort:                 SecretsClient.GetIntFromMap(secrets, "SMTP_PORT"),
		SmtpUser:                 SecretsClient.GetStringFromMap(secrets, "SMTP_USER"),
		SmtpPassword:             SecretsClient.GetStringFromMap(secrets, "SMTP_PASSWORD"),

		NatsUrl:                        SecretsClient.GetStringFromMap(secrets, "NATS_URL"),
		ArtifactStorageEndpoint:        SecretsClient.GetStringFromMap(secrets, "ARTIFACT_STORAGE_ENDPOINT"),
		ArtifactStorageAccessKeyID:     SecretsClient.GetStringFromMap(secrets, "ARTIFACT_STORAGE_ACCESS_KEY_ID"),
		ArtifactStorageSecretAccessKey: SecretsClient.GetStringFromMap(secrets, "ARTIFACT_STORAGE_SECRET_ACCESS_KEY"),
		ArtifactStorageBucket:          SecretsClient.GetStringFromMap(secrets, "ARTIFACT_STORAGE_BUCKET"),
		ArtifactStorageRegion:          SecretsClient.GetStringFromMap(secrets, "ARTIFACT_STORAGE_REGION"),
		ArtifactStorageUseSSL:          SecretsClient.GetBoolFromMap(secrets, "ARTIFACT_STORAGE_USE_SSL"),
		ArtifactSigningKeyring:         SecretsClient.GetStringFromMap(secrets, "ARTIFACT_SIGNING_KEYRING"),
	}

	return vaultConfig, nil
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

# E2E test service

Optional, separately deployable Go service for channel test runs. The HTTP API connects to its
`TestRunnerService` gRPC API, and it connects to the controller's gRPC API. Normal channel execution
and publication do not depend on this service.

`StartRun` resolves the immutable channel plan and queues a run. The lifecycle tracks readiness,
progress, completion, failure, cancellation, and shutdown interruption, with bounded concurrent
execution and idempotent status/cancellation reads. The executor resolves the channel's published HTTP
binding and dispatches its planned inputs on square, linear, quadratic ease-in, or quadratic ease-out
schedules. It records attempted rates, HTTP acceptance/rejection, transport errors, latency, and
one-second progress buckets. Report persistence plugs into the lifecycle separately; until that backend
is configured, completed submissions fail explicitly at report persistence rather than reporting a false
completion. Run history is in memory and unfinished runs are interrupted on service shutdown.

## Configuration

In development, the service authenticates to Vault with `API_VAULT_USERNAME=e2e` and reads
`config/e2e`. In production it uses the injected Vault token. Tests use local defaults and do not
contact Vault.

| Key | Meaning |
| --- | --- |
| `E2E_SERVER_PORT` | gRPC listen port, normally `9004` |
| `CONTROLLER_GRPC_SERVER_URL` | Controller gRPC endpoint |
| `E2E_HTTP_API_BASE_URL` | HTTP API origin used for public channel trigger submissions |
| `E2E_MAX_TOTAL_INPUTS` | Positive service-wide total-input safety ceiling |
| `E2E_MAX_CONCURRENT_RUNS` | Positive limit for active readiness, execution, and reporting work |
| `LOG_LEVEL` | Zerolog level |
| `OTEL_COLLECTOR_ENDPOINT` | Optional OpenTelemetry collector endpoint |

The API's optional `E2E_GRPC_SERVER_URL` points to this service. Leaving it empty disables channel
testing without affecting API startup or normal channel execution.

## Local development

Start the optional local profile with `pnpm nx start platform --profile=e2e`. To enable the API
client, set `E2E_GRPC_SERVER_URL=e2e:9004` in `deploy/platform/local/.env.api` before starting it.

Run the focused tests with `pnpm nx test e2e`. Build a local image with `pnpm nx build e2e`.

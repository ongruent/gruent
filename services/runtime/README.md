# runtime

Kotlin runtime workers that execute published channels. The controller deploys one worker per
deployment of a channel (production or sandbox) to Kubernetes (the local kind cluster in development); the worker loads the channel's signed plan
from artifact storage, consumes the channel's invocations from NATS, and executes the channel's DAG with
Kotlin coroutines and channels.

## End-to-end path (timer → log)

1. The user connects a **Timer** source (`timer-source@1`) to a **Log** action (`log@1`) in the hub and turns
   on **Publish**.
2. The controller compiles and uploads the artifacts (see `services/controller/README.md`) and then applies
   a worker for the plan version (`internal/runtimes`): a `runtime-artifact-storage` Secret and a
   `deployment-<deployment ID>` Deployment in the `gruent-runtime` namespace with `GRUENT_PLAN_KEY` and
   `GRUENT_PLAN_VERSION`.
3. The worker downloads the plan and its signature, verifies them against the controller's public key
   (`ARTIFACT_SIGNING_KEYRING`), builds the graph, and reports `applied` on
   `gruent.v1.runtime.observations.<deployment ID>`. The controller records the observation, so the channel's
   status becomes `PUBLISHED`.
4. The worker schedules the plan's timer binding. Every tick publishes a timer `Invocation` to
   `gruent.v1.invocations.<channel ID>`, which the worker consumes (queue group `runtime.<deployment ID>`),
   admits, and executes: the timer step emits a signal and the log step records it.
5. Execution traces and logs go to the shared OTel collector and ClickHouse tables, and the hub lists them
   through `GET /v1/channels/…/executions`.

A sandbox worker doesn't schedule timers. The controller's `TriggerTimer` publishes a tick to its subject,
`gruent.v1.invocations.sandbox.<deployment ID>`.

## End-to-end path (HTTP → existence → HTTP response)

The API hosts the HTTP source ingress (`services/http-api/services/ingress`, which serves
`routing.Ingress`) at `/v1/trigger/http/<channel ID>`, and at `/v1/trigger/http/sandbox/<deployment ID>` for
sandboxes:

1. Publishing a channel whose source is `http-source@1` writes its signed route entry and routing artifact
   to artifact storage, and deploys its worker as above.
2. The API reconciles its route table from storage every few seconds. A request for a routed channel is
   published as an HTTP `Invocation` to `gruent.v1.invocations.<channel ID>` with NATS request/reply. The
   source step parses the body into the first message, the worker checks it against the source's model, and the HTTP response step that the execution reaches
   sets the reply's status, headers and body. The API answers with the reply as is, without the legacy
   `{"data":…}` envelope. In `async` mode the API answers `202 Accepted` with `{"invocationId":…}` once the
   worker admits the execution.
3. Requests for channels without a published route still go to the legacy trigger. A routed channel answers
   `404`/`405` for other paths and methods, `429` when the worker is at capacity or reached its plan's trigger rate limit, `503` when no worker
   serves the channel (e.g. while it starts), `504` after the source's response timeout and `502` for
   other invocation failures.

To try it locally with `pnpm nx start platform` (which adds the ingress settings to an existing
`deploy/platform/local/.env.api` and rebuilds the API), publish a channel with an HTTP source
(`POST`, `sync`) → existence → HTTP response (`200`, body: input) on `success` / HTTP response (`500`) on
`failure`, wait until it shows `PUBLISHED`, and call it:

```bash
curl -i -X POST http://localhost:9001/v1/trigger/http/<channel ID> \
  -H 'Content-Type: application/json' -d '{"deviceId":"d1"}'   # 200 with the request body
curl -i -X POST http://localhost:9001/v1/trigger/http/<channel ID> \
  -H 'Content-Type: application/json' -d '{}'                  # 500
```

With `deviceId` as an optional text field of the source's model, `{}` takes the `failure` branch. If the model
requires it, or the body has a value of another type, the execution fails at the source instead (also `500`).

The API logs `Routing HTTP triggers to the runtime` when it picks up the channel. After changing the
runtime, run `pnpm nx run runtime:image` and restart the channel's worker so that it uses the new image
(the Deployment itself doesn't change):

```bash
docker exec gruent-control-plane kubectl --kubeconfig /etc/kubernetes/admin.conf \
  -n gruent-runtime rollout restart deployment -l gruent.io/channel-id=<channel ID>
```

## Configuration

| Variable | Meaning |
| --- | --- |
| `GRUENT_DEPLOYMENT_ID` | The deployment that the worker reports for (set by the controller). |
| `GRUENT_DEPLOYMENT_ENVIRONMENT` | `production` or `sandbox`. Sandboxes don't schedule timers (set by the controller). |
| `GRUENT_SANDBOX_SESSION_ID` | The session of a sandbox's worker, which its reports name. With it, the worker repeats `applied` every 15 seconds (set by the controller). |
| `GRUENT_CHANNEL_ID`, `GRUENT_PLAN_KEY`, `GRUENT_PLAN_VERSION` | The plan to serve (set by the controller). |
| `ARTIFACT_SIGNING_KEYRING` | Trusted signing keys, `<key ID>=<base64 public key>,…`. |
| `ARTIFACT_STORAGE_ENDPOINT`, `_BUCKET`, `_REGION`, `_ACCESS_KEY_ID`, `_SECRET_ACCESS_KEY`, `_USE_SSL` | S3-compatible artifact storage. |
| `ARTIFACT_STORAGE_DIR` | Read artifacts from a local directory instead (local runs, tests). |
| `NATS_URL` | NATS server. Without it, invocations only flow within the process. |
| `OTEL_COLLECTOR_ENDPOINT` | OTLP/gRPC collector. Without it, execution telemetry is dropped. |
| `GRUENT_SHUTDOWN_GRACE_SECONDS` | How long a stopping worker drains in-flight executions (default 30). |
| `VAULT_ADDRESS`, and `VAULT_TOKEN` or `VAULT_USERNAME` + `VAULT_PASSWORD` | Vault, to resolve connection secrets (userpass login). Without it, only connections without secrets can be hydrated. |

The controller's settings for workers are `RUNTIME_NAMESPACE`, `RUNTIME_IMAGE`,
`RUNTIME_IMAGE_PULL_POLICY`, `RUNTIME_NATS_URL`, `RUNTIME_OTEL_COLLECTOR_ENDPOINT`,
`RUNTIME_ARTIFACT_STORAGE_ENDPOINT`, `RUNTIME_VAULT_ADDRESS`, `RUNTIME_VAULT_USERNAME` and
`RUNTIME_VAULT_PASSWORD` (passed to workers through the `runtime-vault` Secret; locally the `runtime` Vault
user, which can only read `kv/spaces/*`; sandboxes can get a `VAULT_TOKEN` for their own space instead, see
`services/controller/README.md`) and `NATS_URL` (observations); see
`deploy/platform/local/.env.controller.example`. `pnpm nx start platform` builds the `gruent-runtime:local`
image and loads it into the kind cluster; `pnpm nx run runtime:image` rebuilds it after runtime changes.

```bash
pnpm nx test runtime   # runtime, timer-source and log step tests
pnpm nx build runtime  # build/install/runtime
```

## Decisions

**Step contract (`libs/engine/steps/api`).** The legacy Go node interface had `New`/`Init`/`Exec`/`Deinit`,
long-lived typed I/O channels wired with `Get/SetInput/OutputChans`, `IoData` values with a runtime data
type, and a notify channel through which nodes reported "input received" and "data processed" so the
runtime could tell when an execution finished. The Kotlin contract replaces it with:

- `StepFactory` per exact step library identity (`pluginType`, `pluginVersion`) with the
  `definitionDigest` of the generated configuration type. The runtime rejects a plan step whose pinned
  digest differs, and never resolves "latest". Factories are found with `ServiceLoader`, so built-in steps
  and future step packages register the same way. `create` validates and decodes the configuration with
  the generated type (replacing the legacy `setConfig` + validator).
- `Step.execute(input, output, context)` runs once per execution, as a coroutine, with Kotlin channels for
  input and output. Channels are created per execution, so completion is structural: a step's input closes
  when all upstream steps have returned, and the execution is complete when every step has returned. This
  removes the legacy notify channel and its "processed" counting. `MessageStep` covers the common
  per-message case.
- `SourceStep.receive(trigger)` turns an invocation into the first message. Sources don't own their
  trigger mechanism anymore: the controller compiles source configuration into bindings, and sources (the
  timer trigger here, source services later) produce invocations. The legacy timer's cron scheduler is
  therefore `sources/TimerTrigger`, and the timer step only records the tick and emits a signal.
- `StepMessage` is `SIGNAL`, `JSON` (a parsed `JsonElement`) or `BYTES` (opaque data from a source without a
  model), with a content type, replacing the legacy `IoData` data types.
- `ExecutionContext` carries the execution ID, plan version, trigger and an `ExecutionLogger` scoped to the
  step, replacing the per-node tracer/meter/zerolog setup.
- The previous sketch's mutable `hostCtx`/`scope`/`config` fields and `stop()` that closed shared channels
  were dropped; step instances are created once per applied plan and released with `close()`.

**Execution.** One coroutine per step per execution, bounded channels (backpressure) with fan-out to every
downstream edge and fan-in by counting upstream completions, `withTimeout(maxInvocationMs)`, and failure of
any step cancelling the execution. `Admission` enforces `maxConcurrentExecutions` and
`maxQueuedExecutions`; work beyond both is overflow (timers skip the tick, HTTP answers 429 through the
reply). `RateLimiter` enforces the plan's `rateLimit`, if it has one, across all triggers of the deployment: the
reply to a refused trigger also says how long to wait. Invocations for another plan version, channel, deployment or binding are rejected.

**Payload types.** The source step deserializes the trigger's JSON once, and steps pass the `JsonElement`
along. It is immutable, so branches share it and a step that changes the data emits a new value. Before a step
receives a message, the executor checks it against the step's input model in the plan (`payloads.steps`,
declared or calculated by the controller); the source step checks the trigger's payload against its model.
Fields the model doesn't have are allowed, optional fields can be missing or null, and required fields must have
a value. The first mismatch fails the execution with the step, field path, expected type and actual type, e.g.
`step n_src failed: input.readings[1].celsius: expected number, got string`; values are never included. A
source without a model accepts any payload: JSON is still parsed, and anything else is passed on as bytes. A
plan without a step's model is rejected.

**Timers run in the worker.** The routing contract assigns triggers to source services, which don't run
yet. Until they do, the worker schedules its plan's timer bindings and publishes the invocations to NATS
itself, so the timer path already goes through the same invocation subject, admission and execution as
other sources. Moving timers to a source service only removes `TimerTrigger` from the worker. The cron
syntax matches the controller's validation (robfig/cron with optional seconds and descriptors).

**One dedicated worker per deployment**, `Recreate` strategy for production. A sandbox session's worker is a Pod that is never restarted. Versions never run side by side (publish
strategy `replace`): the old worker stops admitting, drains within the termination grace period, and
reports `stopped`; the controller ignores `stopped` reports for versions that are no longer desired.

**Observability shares the platform pipeline.** Workers export traces and logs over OTLP to the same
collector and ClickHouse tables (`otel_traces`, `otel_logs`) as every other service, instead of a separate
collector and `channel_obsv` database. Resource attributes `gruent.workload=channel`, `gruent.org.id`,
`gruent.space.id` and `gruent.channel.id` identify channel telemetry, and `gruent.deployment.id` and
`gruent.deployment.environment` (`production` or `sandbox`) the deployment; each execution is a root span
`channel.execution` (its trace ID is the execution ID) with `gruent.execution.status`, and each step a child
span `channel.step` with `gruent.step.id`, `gruent.step.name` and `gruent.step.type`. Log entries carry the
same attributes. The API lists executions from the root spans and reads an execution's logs by trace ID,
both filtered by these attributes and the space. The list can be filtered by `environment`. The list's status filter takes a log level (the hub's
`info`/`error` tags: executions with a log entry at that level) or an execution status.

**Log step** (port of the legacy log node): logs at the configured level with the configured message (or
"Signal received"/"Input received"), and records the input in the `data` attribute: pretty JSON after
redaction, UTF-8 text, or base64. Redaction applies the plan's paths (`a.b`, `a[].b`) and fails closed: if
the input isn't JSON, the payload is omitted. A step with a sensitive fields model but no redaction paths
in the plan is rejected. Recorded data is capped at 64 KiB.

**Output ports.** A step can send a message through a named output (`StepMessage.toPort`); the executor then
delivers it only along the plan edges whose `fromPort` is that output, and a message without a port along
every edge. Conditional steps (`ConditionalStep`) send every input, unchanged, to `success` or `failure`.

**Existence step** (port of the legacy existence node): checks the plan step's `compiled.paths` (the
model's leaf fields, or the selected ones) in the JSON input and routes it to `success` when every field
(`match: all`) or at least one (`any`) is present. A path through an array needs every item to have the
field; null counts as missing unless `nullIsMissing` is false. Signals and input that isn't a JSON object go
to `failure`.

**Compare step** (port of the legacy threshold and string compare nodes): evaluates each of the
configured comparisons against the JSON input, with the type the controller compiled from the model
(`compiled.valueTypes`), and routes the input to `success` when every comparison holds (`match: all`) or at
least one does (`any`). Numbers compare exactly (`25` equals `25.0`). A missing or null value, a value of
another type or a path with several values makes its comparison not hold; signals and input that isn't JSON
go to `failure`.

**Transform step** (port of the legacy transform node): applies the plan step's compiled rules to the JSON
input and emits the output object as `application/json`. A missing input value leaves an optional field out
and fails the step for a required one; input that isn't JSON fails the step.

**HTTP source step** (port of the legacy HTTP source node): the plan's HTTP binding carries the route,
method, response mode and timeout, and `routing.Ingress` publishes each request as an invocation and waits
for the reply. The step turns the request body into the execution's first message with the request's
content type, or into a signal when the request has no body. A source with a model therefore needs a JSON body
that matches it. Without a model, input that isn't JSON goes to `failure` in conditional steps.

**HTTP response step** (port of the legacy HTTP response node): the first input of an HTTP-triggered
execution becomes the response (`ExecutionContext.respond`): the configured status and headers, and the input
as the body (JSON is serialized again, so its whitespace can differ from the request) with its content type. The worker sends it as the sync reply once the execution completes, so
later steps still run; without a response step, a completed execution answers 200 with no body.

**Relational database step**: binds the compiled parameters from the JSON input (missing values as NULL)
and runs the statement with a `RelationalDriver` per engine; `PostgresDriver` uses a JDBC PreparedStatement.
It gets its connection from `StepSpec.connections` (see Connection hydration).

**Connection hydration**: when a plan step has `connectionRefs`, the worker downloads the plan's dependency
bundle (`plan.dependencies`), verifies it like the plan, and hydrates each referenced connection: its
attributes, with every `secretFields` entry (`secretref://vault/spaces/<space ID>#<name>`) resolved from the
space's secrets in Vault (`kv/spaces/<space ID>`). Only the plan's own space is resolved, values stay in
memory, and steps get the connections they reference in `StepSpec.connections`. Connections without secrets
(e.g. Postgres without a password) don't need Vault. A missing connection or secret, a connection with
certificates or of a category whose sensitive fields the controller doesn't know fails the plan, and the
worker reports `failed` with the reason. Rotated secrets are picked up when the worker restarts.

**Artifact access** uses a small SigV4 GetObject client instead of an S3 SDK, and the controller's
Ed25519 signature contract (`libs/engine/signing`) is implemented with the JDK.

## Limitations

- Only step library steps with a Kotlin implementation run: `timer-source@1`, `http-source@1`, `log@1`,
  `existence@1`, `compare@1`, `transform@1`, `http-response@1` and `relational-db@1`. Other steps
  (including the message queue source) make the plan fail to apply, and the worker reports `failed`.
- Connections with certificate fields (e.g. MQTT client certificates) are not hydrated yet; only steps
  whose connections use secrets or nothing sensitive can run.
- HTTP replies: sync invocations answer with the HTTP response step's response, or 200 with no body without
  one; 504 on timeout and 500 on failure (including a request body that doesn't match the source's model). Nothing consumes
  queues yet, and downstream events are not produced.
- Deploying happens during `Publish`: if Kubernetes is unreachable, publishing returns an error and must be
  retried; there is no periodic reconciliation of desired state, and the controller doesn't resync workers
  on startup.
- Workers get the controller's artifact storage credentials through a Secret; production needs read-only,
  scoped credentials (or presigned URLs).
- Timers run in the worker, so a worker with more than one replica would fire every tick once per replica.
  Workers are deployed with one replica.

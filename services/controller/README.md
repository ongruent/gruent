# controller

Compiles channels into signed, versioned artifacts and records their desired deployment state. It replaces the legacy `orchestrator`, which worked differently. Kubernetes (with kind for local development) is the only deployment target: publishing deploys a runtime worker per deployment (see [Runtime workers](#runtime-workers)).

## Artifacts

`Publish` compiles a channel's saved configuration into three artifacts:

| Artifact | Contents | Consumer |
| --- | --- | --- |
| **Plan** (`plan.Plan`) | Channel graph, publish strategy, bindings, the payload model of every step, runtime and deployment policies, and metadata. Pins the version of its dependency bundle. | Runtimes |
| **DependencyBundle** (`plan.DependencyBundle`) | Models, connections, and references to secrets and certificates. | Runtimes (hydration) |
| **Routing** (`routing.Artifact`) | Source bindings, expected input models, and concurrency limits. Pins the plan version. | Source services |

An artifact's identity is its kind plus its version, which is `sha256:<hex>` of the artifact's canonical content. The storage key is derived from that identity (`orgs/<org>/spaces/<space>/channels/<channel>/<kind>/<hex>.json`). Artifacts are never overwritten. An unchanged channel always compiles to the same versions. Editor layout and step order don't affect versions; resource and concurrency values do.

A delivery URL is not part of the identity. Later deployment integration will give runtimes short-lived presigned URLs (`artifacts.Presigner`).

### Signing

Each artifact has a detached Ed25519 signature at `<key>.sig` (`signing.Envelope`). The signed message binds the artifact kind to its digest. To verify an artifact, a consumer:

1. Checks that the artifact's digest matches the version it expected.
2. Checks the envelope's format, algorithm and kind.
3. Looks up the key ID in its keyring of trusted public keys.
4. Verifies the signature.

Because a verified plan pins the other artifacts' versions, verifying the plan secures the whole set. See `internal/signing` for the full contract and key rotation. The controller reads its key from `ARTIFACT_SIGNING_KEY_ID` and `ARTIFACT_SIGNING_PRIVATE_KEY` (a base64 Ed25519 seed) and logs its public key on startup.

### Dependency hydration

Models are embedded in the bundle. Connections are embedded with their sensitive values removed:

- Secret fields become `secretref://vault/spaces/<space>#<key>` references.
- Certificate fields become `certref://spaces/<space>/certificates/<id>` references.
- Fields such as client private keys are dropped.
- Connections whose category has unknown sensitive fields are embedded without attributes. Runtimes load them by ID and revision instead.

Runtimes resolve secret and certificate references with their own credentials when they apply a plan. Rotating a secret therefore changes no artifact. See the `plan.DependencyBundle` docs. Runtime workers get Vault credentials from the controller's `RUNTIME_VAULT_ADDRESS`, `RUNTIME_VAULT_USERNAME` and `RUNTIME_VAULT_PASSWORD` (the `runtime-vault` Secret; sandboxes can get [their own token](#sandbox-access) instead) and currently resolve secrets only; see `services/runtime/README.md`.

## Payload types

At runtime, steps exchange parsed JSON values, and the runtime checks every step's input against its model. The controller resolves each step's types from the source's declared model and propagates them through the graph using step type contracts (`internal/types`):

- A timer emits a signal.
- Other sources emit their model, or raw bytes if they don't declare one.
- A transform must declare `outputModel::model`.
- Every other step passes its input through, unless it declares an output model.
- A step that declares `inputModel::model` requires its input to be assignable to that model.
- Edges must carry a data type the target step accepts.

The plan lists the resolved input and output model of every step in `payloads.steps`. A step's input model is the one it declares, or else the calculated type it receives. Each step also gets a list of `variables` (for example `input.device.temperatureC`), so frontend tooling can offer variable references and type-check string templates.

## Soft compilation

`Compile` (gRPC), exposed as `POST /v1/channels/:channelId/compile?spaceId=…`, runs the same validation and type resolution as `Publish`. It returns diagnostics (`severity`, `code`, `message`, `stepId`, `path`), the resolved types, and the versions that publishing would produce. It never uploads artifacts, records state, or contacts a runtime. The request body is one of:

- empty: compile the saved configuration;
- `{"config": …}`: compile a draft configuration;
- `{"step": …, "upstreamType": …}`: compile a single step. `upstreamType` is the upstream step's `output` type from an earlier compilation; omit it for sources.

## Resource and concurrency contract

These settings live in the channel configuration's `runtime` object. The controller doesn't fill them in with defaults.

| Field | Required | Meaning |
| --- | --- | --- |
| `memoryMiB` | yes | Static memory budget. The full budget is reserved (`memoryReservationMiB`), with no discount for low observed usage. |
| `maxConcurrentExecutions` | yes | Maximum number of in-flight executions. Runtimes enforce this limit; it is not an estimate. |
| `maxQueuedExecutions` | no (0) | Bounded queue for work that arrives while every execution slot is in use. |
| `maxInvocationMs` | no | Maximum execution time. |

Work that exceeds both limits is handled by each binding's `overflow`. HTTP sources reject it with `429`, timer sources skip the tick, and message queue sources pause consumption so messages wait in the broker. Sources that don't define overflow handling yet (MQTT) don't compile.

Dedicated and shared runtimes use the same contract. In a dedicated runtime, `memoryMiB` can be used as the container memory limit. In a shared JVM, the reservation only counts against the worker's capacity when scheduling (`plan.WorkerCapacity` subtracts runtime overhead and safety headroom). Channels on a shared worker aren't memory-isolated from each other.

The plan's publish strategy is `replace`. A runtime that applies a new version stops admitting work to the previous version, lets in-flight executions finish, and then switches to the new version.

### Sandbox limits

An operator can limit sandbox deployments with these environment variables of the controller. An unset limit is off, which is the default for all of them. An invalid value stops the controller from starting.

| Variable | Range | Effect |
| --- | --- | --- |
| `SANDBOX_MAX_MEMORY_MIB` | 64–16384 | Caps `memoryMiB`. The worker's container still gets the runtime overhead on top. |
| `SANDBOX_MAX_CPU_MILLIS` | 100–64000 | CPU request and limit of the worker's container, in thousandths of a core. |
| `SANDBOX_MAX_CONCURRENT_EXECUTIONS` | 1–1000 | Caps `maxConcurrentExecutions`. |
| `SANDBOX_MAX_QUEUED_EXECUTIONS` | 0–10000 | Caps `maxQueuedExecutions`. 0 turns the queue off. |
| `SANDBOX_MAX_TRIGGERS_PER_MINUTE` | 1–100000 | Executions that triggers can start in any 60 seconds. |

Caps lower a channel's own setting if it is higher, and never raise it. The compiler applies the limits to sandbox plans only, so they never change a production plan or its version. A sandbox gets changed limits the next time it is started.

The sandbox's worker enforces the trigger rate, because HTTP requests and manual timer triggers both reach it, from any number of API processes. Triggers that are refused don't count towards the rate, and the count starts over when the worker restarts. An HTTP trigger beyond a limit gets `429` with the reason, and with `Retry-After` for the trigger rate. `TriggerTimer` waits until the worker admits the trigger and returns `RESOURCE_EXHAUSTED` with the reason.

## Step library steps

Steps created from the step library (`libs/engine/steps`) carry `metadata.pluginType` and `metadata.pluginVersion`. The compiler resolves that exact definition from the library embedded in the binary, validates the configuration against its schema (errors are reported at `/config/<field>`), and pins the definition's digest in the plan step (`definition`). Their dependencies are the values of named selects: `models` and `connections`. A source's model field declares its output; other steps use `inputModelId` and `outputModelId`. Library steps declare no ports, so their inputs accept any type.

The library source steps compile into bindings:

| Step | Binding |
| --- | --- |
| `http-source@1` | `method`, `responseMode` (`sync` waits up to `responseTimeout` seconds for the reply; `async` answers 202 once a runtime admits the execution), path `/v1/trigger/http/<channel ID>` (a sandbox has [its own](#routing-table)) |
| `timer-source@1` | `cronExpression` (5 fields, optional leading seconds field, or a descriptor), evaluated in UTC |
| `message-queue-source@1` | `broker` (`NATS_CLIENT` or `KAFKA_CONSUMER`), a connection of that category, and the subject or topic |

Every binding names its deployment's invocation subject (see [Routing table](#routing-table)).

The `log@1` action records its input at the configured `level`, with an optional `message`. Its optional `redactionModelId` selects a model whose every field is sensitive. The compiler resolves it into the plan step's `redaction` (paths such as `card.number` or `readings[].token`, replaced with `[REDACTED]`) and adds the model to the dependency bundle. The step's input type is unchanged. Warnings report sensitive fields that the input type doesn't have, and inputs without a model, which can't be checked. Redaction fails closed: input that can't be parsed as JSON is logged without its payload.

Edges out of a library conditional step must leave from its `success` or `failure` output (`unknown_output_port` otherwise); the runtime routes each message to one branch. The `existence@1` conditional selects a model (`modelId`) and optionally some of its `fields`. The compiler resolves them into the plan step's `compiled` (`{"modelRef", "paths"}`, every leaf field of the model by default, in variable syntax such as `readings[].value`), reports fields that aren't part of the model (`unknown_model_field`) and adds the model to the dependency bundle. The input passes through to both branches.

The `compare@1` conditional selects a model (`modelId`) and a list of `comparisons`, combined by `match` (`all`: every comparison holds, `any`: at least one, like the legacy threshold node's `logicalOperator`). Each comparison picks a field of the model (`left`, relative to the input, e.g. `temperatureC`) and compares it with a fixed `value` or another field (`right`). The field's type in the model (`number`, `string` or `boolean`) decides how values compare, so the configuration declares no type. The `operator` is `equal`, `notEqual`, or, for numbers only, `greaterThan`, `greaterThanOrEqual`, `lessThan` or `lessThanOrEqual`. The compiler checks what the schema can't: fields exist in the model and are single text, number or boolean values, the operand that `compareTo` selects is set, fixed values have the field's type, both fields of a comparison have the same type, ordering operators compare numbers, and, when the input type is known, the fields exist in it with the same type. It compiles the type of each comparison into the plan step's `compiled` (`{"modelRef", "valueTypes"}`). Node-only compilation (`CompileStep`) runs the same checks against the upstream type.

The `transform@1` processing step maps its input to an output model (`outputModelId`, the step's output type). Its input type is inferred from the previous step like any other step's (the source's model, the output model of an upstream transform, passed through by conditionals), so it has no input model of its own. Each of its `mappings` sets one output field (`target`, e.g. `location.lat` or `values[].c`) from an input field (`source`: `device.id`, or `readings[].celsius` to map array items by index), a fixed value (`source: "$value"`, whose text `value` is typed by the output field: text, a number or true/false), or text with input fields (`source: "$template"`, `value: "Device {{device.id}}"`). The compiler checks every mapping against the output model and the inferred input type (`invalid_mapping` at `/config/mappings/<index>/<field>`), reports required output fields that nothing is mapped to (`unmapped_required_field`), and compiles the mappings into the plan step's `compiled` rules, marking targets the output model requires. If the input has no fields (a source without a model, or a signal), mappings that read input fields are reported as `untyped_transform_input`; fixed values still work. Node-only compilation (`CompileStep`) checks input fields only when an upstream type is given.

The `http-response@1` action answers the request that started the execution with its `statusCode`, its input as the `body` (or none) and optional `headers`. It is only valid in a channel whose source is an `http-source` with `responseMode: sync` (`http_response_without_http_source`, `http_response_async_source`); the hub only lists it for channels with an HTTP source.

The `relational-db@1` action runs a SQL `statement` against a connection of its `engine` (only `POSTGRES_SERVER` for now; other engines are later drivers). Input values are written as `{{input.device.id}}`. The compiler turns each into a bound parameter (`$1`, `$2`, …, reused for repeated values) in the plan step's `compiled` (`{"engine", "statement", "parameters"}`), so input values never become SQL text. Placeholders in quotes or comments, `$` parameters and dollar quoting are rejected (`invalid_statement`), and with a typed input every value must exist (`unknown_variable`). `POSTGRES_SERVER` connections (created in the hub or with `POST /v1/connections`: `host`, `port` (default 5432), `database`, `username`, `sslMode` (default `prefer`) and `password`, the name of a space secret) embed their attributes with `password` as a secret reference.

## Routing table

Source services never read Postgres. After recording a published version, the controller writes the deployment's signed route table entry (`routing.Entry`). It names the deployment and points to its routing artifact; unpublishing deletes it. Source services list these entries, verify each entry and routing artifact, and reconcile an in-memory table (`routing.Reconciler`). An entry that fails verification never changes routing: the previous routes stay until a later reconciliation succeeds.

A channel's production and its sandbox are routed separately. `routing.Target` derives their names:

| | Production | Sandbox |
| --- | --- | --- |
| Route entry | `routing/v1/channels/<channel ID>.json` | `routing/v1/sandboxes/<deployment ID>.json` |
| HTTP path | `/v1/trigger/http/<channel ID>` | `/v1/trigger/http/sandbox/<deployment ID>` |
| NATS subject | `gruent.v1.invocations.<channel ID>` | `gruent.v1.invocations.sandbox.<deployment ID>` |
| Queue group | `runtime.<deployment ID>` | `runtime.<deployment ID>` |

The path and subject are part of the plan's bindings, so a sandbox plan never has the same version as a production plan. An entry whose routing artifact uses another deployment's path or subject fails verification, and workers reject invocations that name another deployment.

`libs/engine/routing` also defines the `Invocation` message that sources publish to the binding's subject and the `Reply` that runtimes answer with, and `routing.Ingress`, the HTTP source that matches requests against the table and uses request/reply. The API hosts it at the paths above (`services/http-api/services/ingress`): it reconciles the table from artifact storage with read access and the controller's public signing keys (`ARTIFACT_STORAGE_*`, `ARTIFACT_SIGNING_KEYRING`), invokes runtime workers over `NATS_URL`, and sends requests for channels without a route to the legacy trigger. Runtime workers subscribe to their deployment's invocation subject and, until source services run, schedule their plan's timer bindings themselves. Sandboxes don't follow their timers' schedules: `TriggerTimer` (gRPC) sends a timer invocation to a running sandbox instead. Running source services and consuming queues are later work.

## Deployment state

Uploading artifacts is not a deployment. The observed state (`observed_status`) stays `unknown` until a runtime acknowledges a plan version through `deployments.Service.RecordObserved`. `Status` returns `PUBLISHED` only after a runtime acknowledges the desired version. When compilation or upload fails, the failure is recorded (`preparation_status = failed`, with its stage and error), and the last successfully prepared version stays desired.

## Deployments and environments

A channel has at most one deployment in each environment, `production` and `sandbox`. Each has its own ID, desired and observed state (`app.channel_deployments`) and worker, so starting, stopping or losing one doesn't change the other. `Status` takes an `environment`, which is production if it is unset. `Publish` and `Unpublish` only accept production, because a sandbox runs in a [session](#sandbox-sessions). `DeleteDeployments` removes both, and the API calls it before it deletes a channel or space.

Workers are recorded in `app.runtime_workers`, apart from the deployments that reference them. A worker belongs to one environment, and a foreign key prevents it from running deployments of the other. Every deployment has its own worker today; the separate record lets production deployments share workers later.

## Sandboxes and promotion

[SANDBOXES.md](SANDBOXES.md) defines how a channel will move from draft to sandbox to production. A sandbox can run next to production without either receiving the other's triggers. Promotion is not implemented yet, and the HTTP API doesn't expose sandboxes yet.

## Sandbox sessions

`StartSandbox`, `StopSandbox` and `GetSandbox` (gRPC) manage a channel's sandbox session (`app.sandbox_sessions`, `internal/deployments/sessions.go`). Sessions need a cluster and `NATS_URL`.

- **Start** compiles and stores the sandbox plan and the production plan from the same inputs, records the session with the channel version it tests, and deploys the worker. A draft that doesn't compile creates no session.
- **The countdown** starts when the worker reports `applied`. Sandbox workers repeat that report, so it isn't lost if no controller is running. Reports carry the session ID, and those of earlier sessions are ignored.
- **Every 5 seconds** the controller ends expired sessions, fails sessions whose worker exited, disappeared or didn't get ready in time, and removes the worker and route of sessions that are over. A session can therefore run a few seconds longer than its limit. The first check runs on startup, and failed removals are retried at every check.
- **Executions, plans and the session itself are kept.**

Several controllers can run at once: changes are conditional, and a session is locked while one of them deploys or removes its worker.

| Variable | Default | Meaning |
| --- | --- | --- |
| `SANDBOX_SESSION_SECONDS` | 600 | How long a session runs once its worker is ready, up to 604800 (7 days). 0 turns the limit off. |
| `SANDBOX_START_TIMEOUT_SECONDS` | 300 | How long a worker may take to get ready, 1–3600. |

Changes apply to new sessions. An invalid value stops the controller from starting.

## Sandbox access

By default a sandbox worker has the same access as a production worker. Two settings restrict it. Both apply when a sandbox is deployed, before its worker, and neither changes production workers. A cloud release of sandboxes needs both.

**Secrets.** With `RUNTIME_SANDBOX_VAULT_ROLE`, each sandbox gets a Vault token that can only read its own space's secrets (the `sandbox-<session ID>-vault` Secret), instead of the shared `runtime-vault` login. A space's secrets are one Vault entry, so access can't be limited to single secrets. The controller creates tokens with its own login (`CONTROLLER_VAULT_USERNAME`, `CONTROLLER_VAULT_PASSWORD`, and `VAULT_ADDRESS` if it differs from `RUNTIME_VAULT_ADDRESS`), which only needs `update` on `auth/token/create/<role>`. The role allows any entity alias and one policy, which is templated on the alias, the space ID:

```hcl
path "kv/spaces/{{identity.entity.aliases.<accessor of the token auth method>.name}}" {
  capabilities = ["read"]
}
```

See `deploy/platform/local/build/vault/config/entrypoint.sh` for the full setup, which local development uses. The role sets how long tokens are valid (1 hour locally). Workers read secrets when they start and sandboxes never restart, so a longer session isn't affected. Removing a sandbox deletes its Secret; the token itself expires.

**Network.** With `RUNTIME_SANDBOX_NETWORK_POLICY=true`, the controller applies the `runtime-sandbox` NetworkPolicy, which selects every sandbox worker. Nothing can connect to a sandbox. A sandbox can connect to cluster DNS and the public internet, but not to private, link-local or carrier-grade NAT ranges, which contain other workers, internal services and cloud metadata endpoints.

| Setting | Meaning |
| --- | --- |
| `RUNTIME_SANDBOX_ALLOWED_EGRESS` | Destinations to allow as well, `<CIDR, address or namespace>:<port>,…`. List NATS, artifact storage, Vault and the OpenTelemetry collector here if they have private addresses, or workers can't start. |
| `RUNTIME_SANDBOX_DENIED_CIDRS` | CIDRs to block as well, such as public addresses of internal services. |

The cluster's network plugin must enforce NetworkPolicies; Kubernetes accepts them either way. Policies are additive, so another policy that selects these workers can only allow more. Turning the setting off doesn't delete the policy.

## Runtime workers

After recording the desired version and its route entry, `Publish` applies the deployment's runtime worker (`internal/runtimes`): a `deployment-<deployment ID>` Kubernetes Deployment (one replica, `Recreate`, memory = `memoryMiB` + 256 MiB overhead, and a CPU limit if the plan has one) in `RUNTIME_NAMESPACE`, configured with the plan's storage key and version (`libs/engine/workers`), and a `runtime-artifact-storage` Secret. `Unpublish` deletes the Deployment. A sandbox session's worker is a Pod instead, `sandbox-<session ID>`, which Kubernetes never restarts. The controller needs permission to create, patch, get and delete Pods for it. The controller talks to the Kubernetes API with server-side apply, using `KUBECONFIG` or its in-cluster service account; without either, it only prepares artifacts. A deploy failure is returned as a `DeployError` and publishing again retries it.

Workers report `applied`, `failed` and `stopped` on `gruent.v1.runtime.observations.<deployment ID>`. The controller subscribes when `NATS_URL` is set and records them with `RecordObserved`, ignoring `stopped` reports for versions that are no longer desired. See `services/runtime/README.md` for the worker side, decisions and limitations.

Pool provisioning, shared workers, presigned artifact URLs and periodic reconciliation of desired state are not implemented.

## Tests

```bash
pnpm nx test controller
# Also run the Postgres integration test against a migrated database:
CONTROLLER_TEST_DATABASE_URL=postgresql://gruent:gruent@localhost:5432/gruent pnpm nx test controller
```

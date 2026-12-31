# Sandbox lifecycle and promotion contract

How a channel moves from draft to sandbox to production. This is the shared set of states and rules for the sandbox work. **Only separate deployments per environment, their routing, limits, and restricted access are implemented** (see [README.md](README.md#deployments-and-environments)); sessions and promotion are not.

```mermaid
flowchart LR
  Draft -->|start sandbox| Sandbox
  Sandbox -->|session ends| Tested[Tested version]
  Tested -->|promote stored plan| Production
  Draft -->|publish directly| Production
```

## Terms

| Term | Meaning |
| --- | --- |
| **Draft** | The channel's saved configuration, which is always its latest channel version (`app.channel_versions`). |
| **Deployment** | One running copy of a channel in an environment, `sandbox` or `production`. A channel has at most one of each. |
| **Session** | One sandbox run of one channel version, from start to teardown. |
| **Tested version** | The channel version of a session that ended normally, with the production plan stored when the session started. |
| **Promotion** | Deploying a tested version's stored production plan to production. |

A sandbox is optional. Publishing a draft directly to production keeps working as it does now.

## Session states

```mermaid
stateDiagram-v2
  [*] --> starting: plans stored
  starting --> running: worker ready
  starting --> ended: user stops
  starting --> failed: start fails or times out
  running --> ended: user stops or time expires
  running --> failed: worker stops unexpectedly
  ended --> [*]
  failed --> [*]
```

| State | Meaning | Can be promoted |
| --- | --- | --- |
| `starting` | Both plans are stored and the worker is being deployed. | No |
| `running` | The worker reported that it applied the sandbox plan. The countdown starts here. | No, end the session first |
| `ended` | The user stopped the session or its time expired. The session records which. | Yes, if it reached `running` |
| `failed` | The worker failed to start, took too long to start, or stopped unexpectedly. The session records the reason. | No |

- `ended` and `failed` are final. Testing again always creates a new session.
- A channel has at most one session in `starting` or `running`. Starting another is rejected until that one is over.
- Teardown is tracked separately from the state. A failed teardown is retried and doesn't change the session's outcome.
- Promotion is not a session state. It changes the production deployment and leaves the session as it is.

## Starting a sandbox

1. Read one channel version, with the models and connection revisions it uses.
2. Compile a **sandbox plan** and a **production plan** from those same inputs. Sandbox limits and routing apply only to the sandbox plan.
3. Sign and store both plans with their dependency bundles and routing artifacts.
4. Create the session and deploy the sandbox plan.

If either plan doesn't compile or can't be stored, the request returns the error and no session is created. None of these steps change production's desired version, route, or status. In particular, a failed sandbox compilation must not be recorded as a failed production preparation, which `Publish` does for its own failures.

## While a sandbox runs

- **Connections are real.** A sandbox can read and change real data. Stubbing comes later, as the equivalent of a unit test.
- **Timers don't follow their schedule.** Users trigger them manually (`TriggerTimer`).
- **HTTP triggers use the sandbox's own path.** Production's path stays the same, and neither environment receives the other's triggers.
- **Failures are reported, not retried.** This includes Kubernetes: a sandbox worker that exits must not be restarted automatically, as a normal Deployment would do. The user can start a new session.
- **Changes to the draft don't affect the session** or the plans it stored.

When a session is over, its worker and route are removed. Its executions and stored plans are kept.

## Promoting

A tested version can be promoted at any time after its session ends. The stored production plan must be kept for as long as that is possible.

| Production when promoting | Result |
| --- | --- |
| Running the same plan version | Success, without redeploying. |
| Running another version, even one published after the sandbox started | Replaced by the promoted plan. |
| Not published | The promoted plan is published. |
| Has the same desired version but isn't running it, for example after a failed start | The plan is deployed again. |

"Running" means that the desired state is `published` and a worker has acknowledged the desired version (`State.Converged`). A matching desired version alone is not enough.

- **Promotion never recompiles.** Later changes to the draft, its models, or its connections are not included. A changed timer schedule or other setting needs a new sandbox or a direct publish.
- **Secret values are not part of a plan.** Workers resolve them when they start, so a promoted plan uses their current values.
- **The promoted channel version is marked as published**, not the latest draft. The promotion records the version, the time, and the user.
- **Production failures follow the plan's retry policy and failure rules**, for promotions and direct publishes alike. Plans don't have these yet. Until they do, a failed deployment is retried by promoting or publishing again.

## Rules for every deployment

- **Identify a deployment by its own ID and environment**, never by channel ID or plan version. Plans don't name their environment. A sandbox plan's bindings use the sandbox's own path and subject, so it never has the same version as a production plan.
- **Sandbox and production are independent.** Starting, stopping, or losing one never changes the other. Only promotion and direct publishing change production.
- **Existing publish, unpublish, and status operations refer to production.** `app.channels.published_at` does too.
- **Deleting a channel removes both deployments.** An active session is torn down first.

## Open core and cloud

Open core has no deployment limits or allowances. [Sandbox limits](README.md#sandbox-limits) are off by default, and the session time limit is configurable and can be turned off.

One policy check runs before starting a sandbox, promoting, or publishing directly. Open core always allows the action. The cloud fork uses the check for its own rules, including a free allowance per organization, and can return a reason for denying an action.

## Sandbox access and the platform security audit

Sandboxes use real connections, so they keep the secrets of their space and outbound access to the public internet. [README.md](README.md#sandbox-access) describes how they are restricted. What belongs to the sandbox work and what belongs to the platform security audit (GRU-37):

| Sandbox work | Platform security audit |
| --- | --- |
| A Vault token per sandbox, limited to its space | Limiting production workers' Vault access the same way |
| No network access to other workers or to internal services that aren't allowed | Network policies for production workers and platform services |
| | NATS authentication: any worker can publish and subscribe to every subject |
| | Artifact storage credentials, which all workers share and which can read and write every channel's artifacts |

The last two also apply to sandboxes. They need changes to every worker and to the platform services, not only to sandboxes.

## Out of scope

- Message queue sources, until they run on the new runtime.
- Stubbed connections and checks of an execution's side effects.
- Allowance sizes, billing, and production metering.

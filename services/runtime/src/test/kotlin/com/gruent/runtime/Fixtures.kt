package com.gruent.runtime

import com.gruent.runtime.plan.Payload
import com.gruent.runtime.plan.PayloadKind
import com.gruent.runtime.plan.PayloadType
import com.gruent.runtime.plan.Payloads
import com.gruent.runtime.plan.Plan
import com.gruent.runtime.plan.StepPayload
import com.gruent.runtime.steps.StepRegistry
import com.gruent.steps.api.Step
import com.gruent.steps.api.StepCategory
import com.gruent.steps.api.StepFactory
import com.gruent.steps.api.StepSpec
import com.gruent.runtime.telemetry.ExecutionInfo
import com.gruent.runtime.telemetry.ExecutionRecorder
import com.gruent.runtime.telemetry.ExecutionStatus
import com.gruent.runtime.telemetry.ExecutionTelemetry
import com.gruent.runtime.telemetry.StepRecorder
import com.gruent.steps.api.ExecutionLogger
import com.gruent.steps.api.LogLevel
import com.gruent.steps.plugins.existence.v1.ExistenceConfig
import com.gruent.steps.plugins.httpresponse.v1.HttpResponseConfig
import com.gruent.steps.plugins.httpsource.v1.HttpSourceConfig
import com.gruent.steps.plugins.log.v1.LogConfig
import com.gruent.steps.plugins.timersource.v1.TimerSourceConfig
import java.util.Collections
import java.util.concurrent.atomic.AtomicInteger

const val CHANNEL_ID = "ch1"
val PRODUCTION = Deployment("d1", Deployment.PRODUCTION)
val SANDBOX = Deployment("d2", Deployment.SANDBOX)
const val PLAN_VERSION = "sha256:0000000000000000000000000000000000000000000000000000000000000001"

private const val SIGNAL_PAYLOAD = """{"typeId": "sha256:signal", "type": {"kind": "signal"}}"""

/** A model with two optional fields, as the controller resolves it. */
private const val DEVICE_PAYLOAD =
    """{"typeId": "sha256:m1", "modelRef": "m1", "type": {"kind": "object", "modelRef": "m1", "fields": [{"name": "deviceId", "type": {"kind": "string"}}, {"name": "temperatureC", "type": {"kind": "number"}}]}}"""

/**
 * A plan as the controller compiles it for a timer source connected to a log step. Mirrors the Go
 * encoding, including nulls for empty slices.
 */
fun timerToLogPlanJson(
    cron: String = "*/1 * * * * *",
    logConfig: String = """{"level":"info","message":"Tick"}""",
    maxConcurrent: Int = 1,
    maxQueued: Int = 0,
    maxInvocationMs: Long = 0,
    extraSteps: String = "",
    extraEdges: String = "",
    logDigest: String = LogConfig.definitionDigest,
    logRedaction: String = "",
    extraPayloads: String = "",
): String = """
{
  "apiVersion": "gruent.io/v1",
  "kind": "Plan",
  "metadata": {"orgId": "org1", "spaceId": "space1", "channelId": "$CHANNEL_ID", "channelName": "Ticks"},
  "publishStrategy": {"mode": "replace"},
  "channel": {
    "name": "Ticks",
    "graph": {
      "steps": [
        {
          "id": "timer",
          "type": "source.timer-source",
          "version": "1",
          "name": "Timer",
          "definition": {"pluginType": "timer-source", "pluginVersion": 1, "digest": "${TimerSourceConfig.definitionDigest}"},
          "config": {"cronExpression": "$cron"},
          "bindingRef": "timer-timer",
          "modelRefs": null,
          "connectionRefs": null
        },
        {
          "id": "log",
          "type": "action.log",
          "version": "1",
          "name": "Log",
          "definition": {"pluginType": "log", "pluginVersion": 1, "digest": "$logDigest"},
          "config": $logConfig,
          "modelRefs": null,
          "connectionRefs": null
          $logRedaction
        }
        $extraSteps
      ],
      "edges": [
        {"from": "timer", "fromPort": "", "to": "log", "toPort": ""}
        $extraEdges
      ]
    }
  },
  "bindings": {
    "http": null,
    "timer": [
      {
        "bindingId": "timer-timer",
        "stepId": "timer",
        "cronExpression": "$cron",
        "subject": "gruent.v1.invocations.$CHANNEL_ID",
        "inputModelRefs": null,
        "overflow": {"action": "skip"}
      }
    ],
    "messageQueue": null
  },
  "payloads": {"steps": [
    {"stepId": "log", "input": $SIGNAL_PAYLOAD, "output": $SIGNAL_PAYLOAD},
    {"stepId": "timer", "output": $SIGNAL_PAYLOAD}
    $extraPayloads
  ]},
  "dependencies": {"kind": "dependency_bundle", "version": "sha256:2", "key": "k"},
  "policies": {
    "runtime": {
      "executionClass": "standard",
      "concurrency": {"maxConcurrentExecutions": $maxConcurrent, "maxQueuedExecutions": $maxQueued},
      "timeouts": {"maxInvocationMs": $maxInvocationMs}
    },
    "deployment": {"resources": {"allocationMode": "static", "memoryMiB": 256, "memoryReservationMiB": 256}}
  }
}
""".trimIndent()

/** Parses a plan. Steps that a test adds without a payload accept any input, like steps after a source without a model. */
fun timerToLogPlan(json: String = timerToLogPlanJson()): Plan {
    val plan = Plan.parse(json.toByteArray())
    val known = plan.payloads.steps.map { it.stepId }.toSet()
    val opaque = Payload(type = PayloadType(PayloadKind.BYTES))
    val added = plan.channel.graph.steps.filter { it.id !in known }.map { StepPayload(it.id, opaque, opaque) }
    return plan.copy(payloads = Payloads(plan.payloads.steps + added))
}

fun payloadJson(stepId: String, input: String) = """,{"stepId":"$stepId","input":{"typeId":"sha256:$stepId","type":$input}}"""

data class LogEntry(
    val executionId: String,
    val stepId: String,
    val level: LogLevel,
    val message: String,
    val attributes: Map<String, String>
)

/** Telemetry that records log entries and execution results in memory. */
class RecordingTelemetry : ExecutionTelemetry {
    val logs: MutableList<LogEntry> = Collections.synchronizedList(mutableListOf())
    val executions: MutableList<Pair<String, ExecutionStatus>> = Collections.synchronizedList(mutableListOf())
    val steps: MutableList<Pair<String, String>> = Collections.synchronizedList(mutableListOf())
    val errors: MutableList<String?> = Collections.synchronizedList(mutableListOf())
    private val ids = AtomicInteger()

    override fun startExecution(info: ExecutionInfo): ExecutionRecorder {
        val executionId = "exec-${ids.incrementAndGet()}"
        return object : ExecutionRecorder {
            override val executionId: String = executionId

            override fun startStep(stepId: String, stepName: String, stepType: String): StepRecorder =
                object : StepRecorder {
                    override val logger = ExecutionLogger { level, message, attributes ->
                        logs += LogEntry(executionId, stepId, level, message, attributes)
                    }

                    override fun end(error: Throwable?) {
                        steps += executionId to stepId
                    }
                }

            override fun end(status: ExecutionStatus, error: Throwable?) {
                errors += error?.message
                executions += executionId to status
            }
        }
    }
}

/** A processing step factory for tests, pinned by the digest "sha256:<type>". */
fun testFactory(type: String, create: () -> Step): StepFactory = object : StepFactory {
    override val pluginType = type
    override val pluginVersion = 1
    override val definitionDigest = "sha256:$type"
    override val category = StepCategory.PROCESSING

    override fun create(spec: StepSpec): Step = create()
}

/** The steps on the classpath (timer-source@1 and log@1) plus [extra] test steps. */
fun testRegistry(vararg extra: StepFactory): StepRegistry {
    val discovered = StepRegistry.discover()
    val plan = timerToLogPlan()
    return StepRegistry(plan.channel.graph.steps.map { discovered.factory(it) } + extra)
}

fun processingStepJson(id: String, type: String) =
    """,{"id":"$id","type":"processing.$type","name":"$id","definition":{"pluginType":"$type","pluginVersion":1,"digest":"sha256:$type"},"config":{}}"""

fun edgeJson(from: String, to: String, fromPort: String = "") = """,{"from":"$from","fromPort":"$fromPort","to":"$to"}"""

/**
 * A plan as the controller compiles it for an HTTP source (sync) connected to an existence check of
 * `deviceId`, whose success branch answers 200 with the input and whose failure branch answers 500.
 */
fun httpExistencePlanJson(): String = """
{
  "apiVersion": "gruent.io/v1",
  "kind": "Plan",
  "metadata": {"orgId": "org1", "spaceId": "space1", "channelId": "$CHANNEL_ID", "channelName": "Devices"},
  "publishStrategy": {"mode": "replace"},
  "channel": {
    "name": "Devices",
    "graph": {
      "steps": [
        {
          "id": "n_err", "type": "action.http-response", "version": "1", "name": "Failed",
          "definition": {"pluginType": "http-response", "pluginVersion": 1, "digest": "${HttpResponseConfig.definitionDigest}"},
          "config": {"body": "none", "statusCode": 500},
          "modelRefs": [], "connectionRefs": []
        },
        {
          "id": "n_exists", "type": "conditional.existence", "version": "1", "name": "Has device",
          "definition": {"pluginType": "existence", "pluginVersion": 1, "digest": "${ExistenceConfig.definitionDigest}"},
          "config": {"fields": ["deviceId"], "match": "all", "modelId": "m1"},
          "modelRefs": ["m1"], "connectionRefs": [],
          "compiled": {"modelRef": "m1", "paths": ["deviceId"]}
        },
        {
          "id": "n_ok", "type": "action.http-response", "version": "1", "name": "OK",
          "definition": {"pluginType": "http-response", "pluginVersion": 1, "digest": "${HttpResponseConfig.definitionDigest}"},
          "config": {"body": "input", "statusCode": 200},
          "modelRefs": [], "connectionRefs": []
        },
        {
          "id": "n_src", "type": "source.http-source", "version": "1", "name": "HTTP",
          "definition": {"pluginType": "http-source", "pluginVersion": 1, "digest": "${HttpSourceConfig.definitionDigest}"},
          "config": {"method": "POST", "modelId": "m1", "responseMode": "sync", "responseTimeout": 10},
          "bindingRef": "bind_n_src", "modelRefs": ["m1"], "connectionRefs": []
        }
      ],
      "edges": [
        {"from": "n_exists", "fromPort": "failure", "to": "n_err", "toPort": "input"},
        {"from": "n_exists", "fromPort": "success", "to": "n_ok", "toPort": "input"},
        {"from": "n_src", "fromPort": "output", "to": "n_exists", "toPort": "input"}
      ]
    }
  },
  "bindings": {
    "http": [
      {
        "bindingId": "bind_n_src", "stepId": "n_src", "method": "POST", "path": "/v1/trigger/http/$CHANNEL_ID",
        "responseMode": "sync", "timeoutMs": 10000, "subject": "gruent.v1.invocations.$CHANNEL_ID",
        "inputModelRefs": ["m1"], "overflow": {"action": "reject", "httpStatus": 429}
      }
    ],
    "timer": [],
    "messageQueue": []
  },
  "payloads": {"steps": [
    {"stepId": "n_err", "input": $DEVICE_PAYLOAD, "output": $DEVICE_PAYLOAD},
    {"stepId": "n_exists", "input": $DEVICE_PAYLOAD, "output": $DEVICE_PAYLOAD},
    {"stepId": "n_ok", "input": $DEVICE_PAYLOAD, "output": $DEVICE_PAYLOAD},
    {"stepId": "n_src", "output": $DEVICE_PAYLOAD}
  ]},
  "dependencies": {"kind": "dependency_bundle", "version": "sha256:2", "key": "k"},
  "policies": {
    "runtime": {
      "executionClass": "standard",
      "concurrency": {"maxConcurrentExecutions": 4, "maxQueuedExecutions": 4},
      "timeouts": {"maxInvocationMs": 10000}
    },
    "deployment": {"resources": {"allocationMode": "static", "memoryMiB": 256, "memoryReservationMiB": 256}}
  }
}
""".trimIndent()

package com.gruent.runtime.execution

import com.gruent.runtime.plan.PayloadKind
import com.gruent.runtime.plan.PayloadType
import com.gruent.steps.api.StepMessage
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive

/**
 * The first difference between a payload and its model. [path] uses variable syntax with the index of array
 * items, e.g. `input.readings[2].celsius`. Only types are recorded, never values, which can be sensitive.
 */
data class PayloadMismatch(val path: String, val expected: String, val actual: String)

/** Thrown when a step's input doesn't match its model. */
class InvalidPayloadException(val mismatch: PayloadMismatch) :
  Exception("${mismatch.path}: expected ${mismatch.expected}, got ${mismatch.actual}")

/**
 * Checks messages against the models in the plan, on the parsed value.
 *
 * Fields that the model doesn't have are allowed, as in the controller's type checks. A field that isn't
 * required can be missing or null; a required field must have a value.
 */
object PayloadValidation {
  private const val MISSING = "missing"
  private const val ROOT = "input"

  /** Returns the first mismatch, or null if [message] satisfies [type]. */
  fun check(message: StepMessage, type: PayloadType): PayloadMismatch? = when {
    type.kind == PayloadKind.BYTES -> null
    message.kind == StepMessage.Kind.JSON -> check(message.json!!, type)?.let { it.copy(path = ROOT + it.path) }
    message.kind == StepMessage.Kind.SIGNAL && type.kind == PayloadKind.SIGNAL -> null
    else -> PayloadMismatch(ROOT, type.kind.value, if (message.kind == StepMessage.Kind.SIGNAL) "signal" else "non-JSON data")
  }

  /** Paths are relative to [element] and prefixed on the way up, so valid payloads build none. */
  private fun check(element: JsonElement, type: PayloadType): PayloadMismatch? {
    val actual = typeOf(element)
    if (actual != type.kind.value) return PayloadMismatch("", type.kind.value, actual)
    when (element) {
      is JsonObject -> for (field in type.fields) {
        val value = element[field.name]
        val mismatch = when {
          value == null -> if (field.required) PayloadMismatch("", field.type.kind.value, MISSING) else null
          value is JsonNull && !field.required -> null
          else -> check(value, field.type)
        }
        if (mismatch != null) return mismatch.copy(path = ".${field.name}${mismatch.path}")
      }
      is JsonArray -> type.items?.let { items ->
        element.forEachIndexed { index, item ->
          check(item, items)?.let { return it.copy(path = "[$index]${it.path}") }
        }
      }
      is JsonPrimitive -> Unit
    }
    return null
  }

  private fun typeOf(element: JsonElement): String = when (element) {
    is JsonObject -> PayloadKind.OBJECT.value
    is JsonArray -> PayloadKind.ARRAY.value
    is JsonNull -> "null"
    is JsonPrimitive -> when {
      element.isString -> PayloadKind.STRING.value
      element.content == "true" || element.content == "false" -> PayloadKind.BOOLEAN.value
      else -> PayloadKind.NUMBER.value
    }
  }
}

package com.gruent.runtime.execution

import com.gruent.runtime.plan.PayloadType
import com.gruent.runtime.plan.Plan
import com.gruent.steps.api.StepMessage
import kotlinx.serialization.json.Json
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Test
import org.junit.jupiter.params.ParameterizedTest
import org.junit.jupiter.params.provider.CsvSource

class PayloadValidationTest {
  private fun type(json: String) = Plan.json.decodeFromString(PayloadType.serializer(), json)

  private val model = type(
    """
    {"kind":"object","modelRef":"m1","fields":[
      {"name":"active","type":{"kind":"boolean"}},
      {"name":"id","type":{"kind":"string"},"required":true},
      {"name":"location","type":{"kind":"object","fields":[{"name":"lat","type":{"kind":"number"},"required":true}]}},
      {"name":"readings","type":{"kind":"array","items":{"kind":"object","fields":[{"name":"celsius","type":{"kind":"number"}}]}}},
      {"name":"tags","type":{"kind":"array","items":{"kind":"string"}}}
    ]}
    """,
  )

  private fun check(json: String) = PayloadValidation.check(StepMessage.json(Json.parseToJsonElement(json)), model)

  @ParameterizedTest
  @CsvSource(
    delimiter = '|',
    value = [
      """[1] | input | object | array""",
      """null | input | object | null""",
      """{} | input.id | string | missing""",
      """{"id":null} | input.id | string | null""",
      """{"id":1} | input.id | string | number""",
      """{"id":"d","active":"true"} | input.active | boolean | string""",
      """{"id":"d","location":{}} | input.location.lat | number | missing""",
      """{"id":"d","location":{"lat":true}} | input.location.lat | number | boolean""",
      """{"id":"d","readings":{}} | input.readings | array | object""",
      """{"id":"d","readings":[{"celsius":1},{"celsius":"2"}]} | input.readings[1].celsius | number | string""",
      """{"id":"d","tags":["a",null]} | input.tags[1] | string | null""",
    ],
  )
  fun `reports the first field that does not match`(json: String, path: String, expected: String, actual: String) {
    assertEquals(PayloadMismatch(path, expected, actual), check(json))
  }

  @Test
  fun `optional fields can be missing or null and unknown fields are allowed`() {
    assertNull(check("""{"id":"d"}"""))
    assertNull(check("""{"id":"d","active":null,"location":null,"other":[1]}"""))
    assertNull(check("""{"id":"d","active":false,"location":{"lat":-1.5e3},"readings":[{"celsius":1},{}],"tags":[]}"""))
  }

  @Test
  fun `signals and bytes only match their own types`() {
    val signal = type("""{"kind":"signal"}""")
    val bytes = type("""{"kind":"bytes"}""")
    val json = StepMessage.json(Json.parseToJsonElement("1"))
    val raw = StepMessage.bytes("raw".toByteArray())

    assertNull(PayloadValidation.check(StepMessage.signal(), signal))
    assertEquals(PayloadMismatch("input", "signal", "number"), PayloadValidation.check(json, signal))
    assertEquals(PayloadMismatch("input", "object", "signal"), PayloadValidation.check(StepMessage.signal(), model))
    assertEquals(PayloadMismatch("input", "object", "non-JSON data"), PayloadValidation.check(raw, model))
    // A source without a model accepts any request.
    for (message in listOf(json, raw, StepMessage.signal())) assertNull(PayloadValidation.check(message, bytes))
  }
}

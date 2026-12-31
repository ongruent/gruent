package com.gruent.runtime

import com.gruent.runtime.invocations.InMemoryMessageBus
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.cancel
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Test

class ObservationReporterTest {
  private fun reported(deploymentId: String?, subject: String) = runBlocking {
    val scope = CoroutineScope(Dispatchers.Default)
    try {
      val bus = InMemoryMessageBus(scope)
      val received = CompletableDeferred<ByteArray>()
      bus.subscribe(subject, "test") { received.complete(it.data) }
      ObservationReporter(bus, "c1", "sha256:1", deploymentId).report(Observation.APPLIED)
      Json.parseToJsonElement(withTimeout(5000) { received.await() }.decodeToString()).jsonObject
    } finally {
      scope.cancel()
    }
  }

  @Test
  fun `reports identify the deployment`() {
    val observation = reported("d1", "gruent.v1.runtime.observations.d1")
    assertEquals("d1", observation["deploymentId"]?.jsonPrimitive?.content)
    assertEquals("c1", observation["channelId"]?.jsonPrimitive?.content)
  }

  @Test
  fun `a worker without a deployment ID reports for its channel`() {
    val observation = reported(null, "gruent.v1.runtime.observations.c1")
    assertNull(observation["deploymentId"])
    assertEquals("c1", observation["channelId"]?.jsonPrimitive?.content)
  }
}

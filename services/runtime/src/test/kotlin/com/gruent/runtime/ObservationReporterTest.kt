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
import org.junit.jupiter.api.Test

class ObservationReporterTest {
  @Test
  fun `reports identify the deployment`() = runBlocking {
    val scope = CoroutineScope(Dispatchers.Default)
    try {
      val bus = InMemoryMessageBus(scope)
      val received = CompletableDeferred<ByteArray>()
      bus.subscribe("gruent.v1.runtime.observations.d1", "test") { received.complete(it.data) }
      ObservationReporter(bus, "d1", "c1", "sha256:1", sessionId = "s1").report(Observation.APPLIED)
      val observation = Json.parseToJsonElement(withTimeout(5000) { received.await() }.decodeToString()).jsonObject
      assertEquals("d1", observation["deploymentId"]?.jsonPrimitive?.content)
      assertEquals("s1", observation["sessionId"]?.jsonPrimitive?.content)
      assertEquals("c1", observation["channelId"]?.jsonPrimitive?.content)
    } finally {
      scope.cancel()
    }
  }
}

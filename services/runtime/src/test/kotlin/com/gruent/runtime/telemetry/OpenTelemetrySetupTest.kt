package com.gruent.runtime.telemetry

import com.gruent.runtime.SANDBOX
import com.gruent.runtime.timerToLogPlan
import com.gruent.runtime.timerToLogPlanJson
import io.opentelemetry.api.common.AttributeKey
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Test

class OpenTelemetrySetupTest {
  @Test
  fun `telemetry names the deployment and its environment`() {
    val metadata = timerToLogPlan(timerToLogPlanJson()).metadata
    val attributes = RuntimeOpenTelemetry.resource(metadata, SANDBOX, "development").attributes
    fun value(name: String) = attributes.get(AttributeKey.stringKey(name))
    assertEquals(SANDBOX.id, value("gruent.deployment.id"))
    assertEquals("sandbox", value("gruent.deployment.environment"))
    assertEquals("development", value("deployment.environment"))
    assertEquals(metadata.channelId, value("gruent.channel.id"))
  }
}

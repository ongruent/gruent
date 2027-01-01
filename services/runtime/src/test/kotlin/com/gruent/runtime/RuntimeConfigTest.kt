package com.gruent.runtime

import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.assertThrows

class RuntimeConfigTest {
  private val environment = mapOf(
    RuntimeConfig.DEPLOYMENT_ID to "d1",
    RuntimeConfig.DEPLOYMENT_ENVIRONMENT to "sandbox",
    RuntimeConfig.CHANNEL_ID to "c1",
    RuntimeConfig.PLAN_KEY to "plan.json",
    RuntimeConfig.PLAN_VERSION to "sha256:1",
    RuntimeConfig.STORAGE_DIR to "/tmp",
    RuntimeConfig.SIGNING_KEYRING to "test=Pq48nVKCNmPjOGPdi1fNgC0OshAyH8qdTfpqO/Qj8eE=",
  )

  @Test
  fun `the deployment ID is required`() {
    assertEquals("d1", RuntimeConfig.fromEnvironment(environment).deployment.id)
    val error = assertThrows<IllegalArgumentException> { RuntimeConfig.fromEnvironment(environment - RuntimeConfig.DEPLOYMENT_ID) }
    assertEquals("GRUENT_DEPLOYMENT_ID is required", error.message)
  }

  @Test
  fun `only sandboxes have a session`() {
    assertEquals(null, RuntimeConfig.fromEnvironment(environment).deployment.sessionId)
    assertEquals("s1", RuntimeConfig.fromEnvironment(environment + (RuntimeConfig.SESSION_ID to "s1")).deployment.sessionId)
  }

  // A sandbox that ran as production would follow its timers' schedules.
  @Test
  fun `the deployment environment is required`() {
    assertEquals(Deployment("d1", "sandbox"), RuntimeConfig.fromEnvironment(environment).deployment)
    assertThrows<IllegalArgumentException> { RuntimeConfig.fromEnvironment(environment - RuntimeConfig.DEPLOYMENT_ENVIRONMENT) }
    assertThrows<IllegalArgumentException> { RuntimeConfig.fromEnvironment(environment + (RuntimeConfig.DEPLOYMENT_ENVIRONMENT to "staging")) }
  }
}

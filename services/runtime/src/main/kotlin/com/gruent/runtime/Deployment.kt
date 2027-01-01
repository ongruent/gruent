package com.gruent.runtime

/**
 * The deployment a worker runs: a channel in an environment. A sandbox runs in a session, whose ID tells its
 * worker's reports apart from those of the sandbox's earlier workers.
 */
data class Deployment(val id: String, val environment: String, val sessionId: String? = null) {
  init {
    require(environment == PRODUCTION || environment == SANDBOX) { "unknown deployment environment $environment" }
  }

  /** Sandboxes don't follow their timers' schedules; users trigger them through the controller. */
  val schedulesTimers: Boolean get() = environment == PRODUCTION

  companion object {
    /** Match `routing.EnvironmentProduction` and `routing.EnvironmentSandbox` in Go. */
    const val PRODUCTION = "production"
    const val SANDBOX = "sandbox"
  }
}

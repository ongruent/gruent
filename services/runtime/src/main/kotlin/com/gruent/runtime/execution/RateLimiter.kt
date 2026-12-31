package com.gruent.runtime.execution

import java.time.Duration

/**
 * Enforces the plan's trigger rate limit (policies.runtime.rateLimit): at most [maxPerMinute] triggers in any
 * 60 seconds. The deployment's worker is the only place that sees all of its triggers, whichever source
 * service or API process they come from. The count starts over when the worker restarts.
 */
class RateLimiter(private val maxPerMinute: Int, private val nanoTime: () -> Long = System::nanoTime) {
  init {
    require(maxPerMinute >= 1) { "maxTriggersPerMinute must be at least 1" }
  }

  /** When the triggers of the last minute were allowed, oldest first. */
  private val allowed = ArrayDeque<Long>()

  /** Counts a trigger and returns null, or returns how long to wait if the limit is reached. */
  @Synchronized
  fun tryAcquire(): Duration? {
    val now = nanoTime()
    while (allowed.isNotEmpty() && now - allowed.first() >= WINDOW_NANOS) allowed.removeFirst()
    if (allowed.size >= maxPerMinute) return Duration.ofNanos(WINDOW_NANOS - (now - allowed.first()))
    allowed.addLast(now)
    return null
  }

  private companion object {
    val WINDOW_NANOS: Long = Duration.ofMinutes(1).toNanos()
  }
}

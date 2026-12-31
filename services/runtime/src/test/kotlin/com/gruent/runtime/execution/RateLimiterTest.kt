package com.gruent.runtime.execution

import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertThrows
import org.junit.jupiter.api.Test
import java.time.Duration

class RateLimiterTest {
  private var now = Duration.ZERO
  private fun limiter(maxPerMinute: Int) = RateLimiter(maxPerMinute) { now.toNanos() }

  @Test
  fun `allows the limit in any 60 seconds`() {
    val limiter = limiter(2)
    assertNull(limiter.tryAcquire())
    now = Duration.ofSeconds(40)
    assertNull(limiter.tryAcquire())
    assertEquals(Duration.ofSeconds(20), limiter.tryAcquire())

    // The first trigger leaves the window, but the second one still counts.
    now = Duration.ofSeconds(60)
    assertNull(limiter.tryAcquire())
    assertEquals(Duration.ofSeconds(40), limiter.tryAcquire())
  }

  @Test
  fun `refused triggers don't extend the wait`() {
    val limiter = limiter(1)
    assertNull(limiter.tryAcquire())
    repeat(10) {
      now += Duration.ofSeconds(5)
      limiter.tryAcquire()
    }
    now = Duration.ofSeconds(60)
    assertNull(limiter.tryAcquire())
  }

  @Test
  fun `rejects a limit below one`() {
    assertThrows(IllegalArgumentException::class.java) { limiter(0) }
  }
}

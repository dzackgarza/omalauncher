package dev.omalauncher.linux

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class GuestSchedulerTest {
    @Test
    fun nativeReloadAndRemovalReplaceOneRegistration() {
        val requests = mutableListOf<Long?>()
        fun report(line: String, consumed: Boolean = false) {
            WakeEvent.parse(line).updateRegistration(requests.lastOrNull(), consumed) { requests.add(it) }
        }

        report("OMALAUNCHER_WAKE_V1 100 400 0")
        report("OMALAUNCHER_WAKE_V1 110 400 0")
        report("OMALAUNCHER_WAKE_V1 120 200 0")
        report("OMALAUNCHER_WAKE_V1 130 200 0", consumed = true)
        report("OMALAUNCHER_WAKE_V1 140 0 0")
        report("OMALAUNCHER_WAKE_V1 150 0 0")
        report("OMALAUNCHER_WAKE_V1 160 200 0")
        assertEquals(listOf(400L, 200L, 200L, null, 200L), requests)
    }

    @Test
    fun residentDispatchRequestsFiniteWorkEvenWithoutAnotherDeadline() {
        val requests = mutableListOf<Long?>()
        WakeEvent.parse("OMALAUNCHER_WAKE_V1 120 180 2").updateRegistration(120L, false) { requests.add(it) }
        assertTrue(requests.isEmpty())
        WakeEvent.parse("OMALAUNCHER_WAKE_V1 120 0 2").updateRegistration(null, false) { requests.add(it) }
        WakeEvent.parse("OMALAUNCHER_WAKE_V1 121 180 1").updateRegistration(0L, false) { requests.add(it) }
        assertEquals(listOf(0L), requests)
    }

    @Test
    fun wakeIgnoresBufferedIdleThenWaitsForBothNativeQueuesAndFutureDeadline() {
        val finishes = mutableListOf<Boolean>()
        val wake = WakeDispatch { finishes.add(it) }
        assertFalse(wake.accept(WakeEvent.parse("OMALAUNCHER_WAKE_V1 119 120 0")))
        wake.signal()
        assertFalse(wake.accept(WakeEvent.parse("OMALAUNCHER_WAKE_V1 120 180 2")))
        assertFalse(wake.accept(WakeEvent.parse("OMALAUNCHER_WAKE_V1 121 0 1")))
        assertFalse(wake.accept(WakeEvent.parse("OMALAUNCHER_WAKE_V1 122 122 0")))
        assertFalse(wake.accept(WakeEvent.parse("OMALAUNCHER_WAKE_V1 123 122 0")))
        assertTrue(finishes.isEmpty())
        assertTrue(wake.accept(WakeEvent.parse("OMALAUNCHER_WAKE_V1 124 180 0")))
        wake.cancel(retry = true)
        assertFalse(wake.accept(WakeEvent.parse("OMALAUNCHER_WAKE_V1 125 180 0")))
        assertEquals(listOf(false), finishes)
    }

    @Test
    fun cancellationWinsOverLateOutputAndFailureRequestsRetryOnce() {
        val finishes = mutableListOf<Boolean>()
        val stopped = WakeDispatch { finishes.add(it) }
        stopped.signal()
        stopped.cancel(retry = false)
        val empty = WakeEvent.parse("OMALAUNCHER_WAKE_V1 125 0 0")
        assertFalse(stopped.accept(empty))
        stopped.cancel(retry = true)
        assertTrue(finishes.isEmpty())

        val interrupted = WakeDispatch { finishes.add(it) }
        interrupted.cancel(retry = true)
        interrupted.signal()
        assertFalse(interrupted.accept(empty))
        val restored = WakeDispatch { finishes.add(it) }
        restored.signal()
        assertTrue(restored.accept(empty))
        assertEquals(listOf(true, false), finishes)
    }

    @Test
    fun activeAppsStopKeepsTimersWithoutStartingServers() {
        val stop = LinuxExit("main", 10, true, "[STOP APP]")
        val policy = BackgroundPolicy.Always.afterExit(stop, stopped = false)
        assertTrue(BackgroundPolicy.Always.schedule(true, false))
        assertTrue(policy.schedule(true, false))
        assertFalse(policy.supervise(true, false, interactive = false, foreground = true))
        assertFalse(BackgroundPolicy.Off.schedule(true, false))
        for (choice in BackgroundPolicy.entries) {
            assertFalse(choice.schedule(false, false))
            assertFalse(choice.schedule(true, true))
        }
    }

    @Test(expected = IllegalArgumentException::class)
    fun invalidActivityCannotReleaseAFiniteWake() {
        WakeEvent.parse("OMALAUNCHER_WAKE_V1 100 0 -1")
    }
}

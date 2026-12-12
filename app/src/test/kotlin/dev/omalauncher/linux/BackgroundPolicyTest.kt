package dev.omalauncher.linux

import dev.omalauncher.linux.BackgroundPolicy.Always
import dev.omalauncher.linux.BackgroundPolicy.Off
import dev.omalauncher.linux.BackgroundPolicy.Scheduled
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class BackgroundPolicyTest {
    @Test
    fun stopAndRemovalBlockEveryEntryPoint() {
        for (policy in BackgroundPolicy.entries) {
            assertFalse(policy.restore(installed = false, stopped = false))
            assertFalse(policy.restore(installed = true, stopped = true))
            assertFalse(policy.supervise(false, false, interactive = true, foreground = true))
            assertFalse(policy.supervise(true, true, interactive = true, foreground = true))
            assertFalse(policy.keepAwake(false, false, foreground = true, ready = true))
            assertFalse(policy.keepAwake(true, true, foreground = true, ready = true))
        }
    }

    @Test
    fun onlyContinuousOperationRestoresHeadlessServices() {
        for (policy in listOf(Off, Scheduled)) {
            assertFalse(policy.restore(true, false))
            assertFalse(policy.supervise(true, false, interactive = false, foreground = true))
            assertTrue(policy.supervise(true, false, interactive = true, foreground = false))
            assertFalse(policy.keepAwake(true, false, foreground = true, ready = true))
        }
        assertTrue(Always.restore(true, false))
        assertTrue(Always.supervise(true, false, interactive = false, foreground = true))
        assertFalse(Always.supervise(true, false, interactive = false, foreground = false))
        assertFalse(Always.keepAwake(true, false, foreground = false, ready = true))
        assertFalse(Always.keepAwake(true, false, foreground = true, ready = false))
        assertTrue(Always.keepAwake(true, false, foreground = true, ready = true))
    }

    @Test
    fun deliberateStopWithdrawsOnlyContinuousAuthorization() {
        for (prefix in listOf("[STOP APP]", "[FORCE STOP]")) {
            val exit = LinuxExit("main", 30, true, "$prefix package stopped")
            assertFalse(exit.ambiguous)
            assertEquals(Scheduled, Always.afterExit(exit, stopped = false))
            assertEquals(Scheduled, Scheduled.afterExit(exit, stopped = false))
            assertEquals(Off, Off.afterExit(exit, stopped = false))
            assertEquals(Always, Always.afterExit(exit, stopped = true))
        }
        for (description in listOf(null, "", "vendor stop", "[REMOVE TASK")) {
            val exit = LinuxExit("main", 30, true, description)
            assertTrue(exit.ambiguous)
            assertEquals(Scheduled, Always.afterExit(exit, stopped = false))
        }
    }

    @Test
    fun ordinaryDeathAndMissingEvidencePreserveAuthorization() {
        for (prefix in listOf("[REMOVE TASK]", "[PACKAGE UPDATE]", "[KILL BACKGROUND]")) {
            val exit = LinuxExit("main", 30, true, "$prefix details")
            assertEquals(Always, Always.afterExit(exit, stopped = false))
        }
        assertEquals(Always, Always.afterExit(LinuxExit("main", 30, false, "[STOP APP]"), false))
        assertEquals(Always, Always.afterExit(null, false))
    }

    @Test
    fun latestMainExitIsConsumedOnceAndCannotOverrideNewConsent() {
        val stop = LinuxExit("main", 20, true, "[STOP APP]")
        val death = LinuxExit("main", 25, false, null)
        val records = listOf(stop.copy(process = "main:worker", timestamp = 40), stop, death)
        assertEquals(death, LinuxExit.latest(records, "main", consumed = 10, chosen = 15))
        assertNull(LinuxExit.latest(records, "main", consumed = 25, chosen = 15))
        assertNull(LinuxExit.latest(records, "main", consumed = 10, chosen = 25))
        assertEquals(stop, LinuxExit.latest(listOf(stop), "main", consumed = 10, chosen = 15))
    }
}

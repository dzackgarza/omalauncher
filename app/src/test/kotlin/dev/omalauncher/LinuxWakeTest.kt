package dev.omalauncher

import android.app.ApplicationExitInfo
import dev.omalauncher.linux.BackgroundPolicy
import dev.omalauncher.linux.LinuxAuthorization
import dev.omalauncher.linux.LinuxExit
import dev.omalauncher.linux.ManagerSession
import java.io.EOFException
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class LinuxWakeTest {
    @Test
    fun missingFilteredDisplacedAndUnclassifiedHistoryCannotDistinguishStopFromDeath() {
        val summary = "session".encodeToByteArray()
        val death = LinuxExit.observed("main", 10, ApplicationExitInfo.REASON_SIGNALED, null, summary)
        val stop = LinuxExit.observed("main", 10, ApplicationExitInfo.REASON_USER_REQUESTED, "[STOP APP]", summary)
        for (actual in listOf(death, stop)) {
            for (history in listOf(
                emptyList(), listOf(actual.copy(process = "other")), listOf(actual.copy(timestamp = 4)),
                listOf(death.copy(marker = "earlier")), listOf(LinuxExit.observed("main", 10, ApplicationExitInfo.REASON_UNKNOWN, null, summary)),
                listOf(stop.copy(description = null)),
            )) {
                val observed = LinuxExit.latest(history, "main", 5, 6)
                val auth = LinuxAuthorization(BackgroundPolicy.Always, "session", observed, true)
                assertEquals(BackgroundPolicy.Always, auth.requested)
                assertEquals(BackgroundPolicy.Scheduled, auth.effective)
                auth.choose(BackgroundPolicy.Always)
                assertEquals(BackgroundPolicy.Always, auth.effective)
            }
        }
        assertEquals(BackgroundPolicy.Always, LinuxAuthorization(BackgroundPolicy.Always, "session", death, true).effective)
        val unmatched = death.copy(marker = null)
        assertEquals(BackgroundPolicy.Scheduled, LinuxAuthorization(BackgroundPolicy.Always, "session", unmatched, true).effective)
        val sticky = LinuxAuthorization(BackgroundPolicy.Always, "session", null, true)
        sticky.stickyRestart()
        assertEquals(BackgroundPolicy.Always, sticky.effective)
        val withdrawn = LinuxAuthorization(BackgroundPolicy.Always.afterExit(stop, false), "session", stop, true)
        withdrawn.stickyRestart()
        assertEquals(BackgroundPolicy.Scheduled, withdrawn.effective)
    }

    @Test
    fun consumedDeadlineRearmsAfterFinishButCancellationAndOsRetryAreDistinct() {
        val events = mutableListOf<Long?>()
        val slot = WakeSlot { events.add(it) }
        slot.publish(50)
        assertTrue(slot.begin("active"))
        assertFalse(slot.begin("duplicate"))
        slot.publish(90)
        slot.publish(50)
        slot.finish("stale", false) { error("stale finish") }
        slot.finish("active", false) { events.add(-1) }
        slot.finish("active", false) { error("duplicate finish") }
        assertEquals(listOf(50L, -1L, 50L), events)
        assertTrue(slot.begin("timeout"))
        slot.publish(80)
        slot.finish("timeout", true) {}
        assertEquals(3, events.size)
        assertTrue(slot.begin("retried"))
        slot.publish(null)
        slot.finish("retried", false) { events.add(-2) }
        assertEquals(listOf(50L, -1L, 50L, -2L, null), events)
    }

    private fun event(revision: Int, ack: Int, pending: Int, deadline: Long, generation: String = "owner", wake: Long? = null) =
        """{"v":1,"generation":"$generation","revision":$revision,"mode":"finite","deferredUsec":$deadline,"wakeUsec":$wake,"pending":$pending,"ack":$ack}"""

    @Test
    fun commandSurvivesDeadlineAdvanceAndReloadUntilAcknowledgedWorkDrains() = runBlocking {
        val process = ProcessBuilder(
            "sh", "-ec",
            """
                echo '${event(1, 0, 0, 100, wake = 42)}'
                read -r request
                echo "${'$'}request" >&2
                sleep 1 &
                pid=$!
                echo '${event(2, 0, 0, 200)}'
                echo '${event(3, 1, 1, 300)}'
                echo '${event(9, 1, 0, 999, "foreign")}'
                echo '${event(2, 1, 0, 998)}'
                echo '${event(4, 0, 1, 9007199254740993)}'
                wait "${'$'}pid"
                echo '${event(5, 0, 0, 9007199254740993)}'
                read -r request
                echo "${'$'}request" >&2
            """.trimIndent(),
        ).start()
        val session = ManagerSession(process)
        val armed = mutableListOf<Long?>()
        val slot = WakeSlot { armed.add(it) }
        val commands = java.util.concurrent.ConcurrentLinkedQueue<String>()
        val revisions = mutableListOf<Long>()
        val wakeDeadlines = mutableListOf<Long?>()
        assertTrue(slot.begin("job"))
        val reader = launch {
            session.read({
                revisions.add(it.revision)
                wakeDeadlines.add(it.deadlines.wake)
                slot.publish(it.deadlines.earliest)
            }, { commands.add(it) })
        }
        withTimeout(5000) {
            session.request("reconcile").await()
            assertEquals(listOf(1L, 2L, 3L, 4L, 5L), revisions)
            assertEquals(listOf(42L, null, null, null, null), wakeDeadlines)
            assertTrue(armed.isEmpty())
            slot.finish("job", false) { armed.add(-1) }
            session.stop("sleep")
            reader.join()
        }
        assertEquals(0, process.exitValue())
        assertEquals(listOf(-1L, 9007199254740993L), armed)
        assertEquals(9007199254741L, wakeMillis(armed.last()!!))
        assertEquals(listOf("reconcile", "sleep"), commands.mapIndexed { index, line ->
            val request = org.json.JSONObject(line)
            assertEquals(index + 1, request.getInt("id"))
            assertEquals("owner", request.getString("generation"))
            request.getString("action")
        })
    }

    @Test
    fun connectionLossAfterAckIsNotCompletion() = runBlocking {
        val child = ProcessBuilder("sh", "-ec", "echo '${event(1, 0, 0, 1)}'; read -r request; echo '${event(2, 1, 1, 2)}'").start()
        val session = ManagerSession(child)
        val reader = launch { session.read({}, {}) }
        val failure = runCatching { withTimeout(5000) { session.request("reconcile").await() } }.exceptionOrNull()
        reader.join()
        assertTrue(failure is EOFException)
    }

    @Test
    fun cancellationDrainsPendingWorkBeforeSeparateShutdown() = runBlocking {
        val child = ProcessBuilder(
            "sh", "-ec",
            """
                echo '${event(1, 0, 1, 5)}'
                read -r mode
                echo "${'$'}mode" >&2
                echo '${event(2, 1, 1, 5)}'
                read -r clock
                echo "${'$'}clock" >&2
                echo '${event(3, 2, 1, 10)}'
                read -r cancel
                echo "${'$'}cancel" >&2
                echo '${event(4, 3, 1, 10)}'
                echo '${event(5, 0, 0, 10)}'
                read -r stop
                echo "${'$'}stop" >&2
            """.trimIndent(),
        ).start()
        val commands = java.util.concurrent.ConcurrentLinkedQueue<String>()
        val session = ManagerSession(child)
        val reader = launch { session.read({}, { commands.add(it) }) }
        withTimeout(5000) {
            val mode = session.request("mode", false)
            val clock = session.request("clock")
            session.request("cancel").await()
            assertTrue(mode.isCompleted && clock.isCompleted)
            session.stop("shutdown")
            reader.join()
        }
        val messages = commands.map { org.json.JSONObject(it) }
        assertEquals("finite", messages.first().getString("mode"))
        assertEquals(listOf("mode", "clock", "cancel", "shutdown"), messages.map { it.getString("action") })
        assertEquals(0, child.exitValue())
    }
}

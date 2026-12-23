package dev.omalauncher.linux

import android.app.ApplicationExitInfo
import android.os.Build
import androidx.annotation.RequiresApi

enum class BackgroundPolicy {
    Off,
    Scheduled,
    Always;

    fun restore(installed: Boolean, stopped: Boolean) = this == Always && installed && !stopped

    fun supervise(installed: Boolean, stopped: Boolean, interactive: Boolean, foreground: Boolean) =
        installed && !stopped && (interactive || (this == Always && foreground))

    fun keepAwake(installed: Boolean, stopped: Boolean, foreground: Boolean, ready: Boolean) =
        restore(installed, stopped) && foreground && ready

    fun afterExit(exit: LinuxExit?, stopped: Boolean): BackgroundPolicy =
        if (!stopped && this == Always && exit?.withdraws == true) Scheduled else this
}

data class LinuxExit(
    val process: String,
    val timestamp: Long,
    val userRequested: Boolean,
    val description: String?,
    val marker: String? = null,
    val ordinary: Boolean = false,
) {
    private val reason = description?.takeIf { it.startsWith('[') && ']' in it }?.substringBefore(']')?.drop(1)

    val ambiguous get() = userRequested && reason !in knownReasons
    val withdraws get() = userRequested && (ambiguous || reason == "STOP APP" || reason == "FORCE STOP")

    fun confirmsDeath(previous: String?) =
        previous != null && marker == previous && ordinary && !userRequested

    companion object {
        private val knownReasons = setOf("STOP APP", "FORCE STOP", "REMOVE TASK", "PACKAGE UPDATE", "KILL BACKGROUND")

        @RequiresApi(30)
        fun observed(process: String, timestamp: Long, reason: Int, description: String?, summary: ByteArray?) =
            LinuxExit(
                process, timestamp, reason == ApplicationExitInfo.REASON_USER_REQUESTED,
                description, summary?.decodeToString(),
                when (reason) {
                    ApplicationExitInfo.REASON_SIGNALED, ApplicationExitInfo.REASON_LOW_MEMORY,
                    ApplicationExitInfo.REASON_CRASH, ApplicationExitInfo.REASON_CRASH_NATIVE,
                    ApplicationExitInfo.REASON_ANR, ApplicationExitInfo.REASON_PERMISSION_CHANGE -> true
                    else -> Build.VERSION.SDK_INT >= 34 && reason == ApplicationExitInfo.REASON_PACKAGE_UPDATED
                },
            )

        fun latest(exits: List<LinuxExit>, main: String, consumed: Long, chosen: Long) =
            exits.filter { it.process == main && it.timestamp > consumed && it.timestamp > chosen }.maxByOrNull { it.timestamp }
    }
}

internal class LinuxAuthorization(
    var requested: BackgroundPolicy,
    previous: String?,
    exit: LinuxExit?,
    activeApps: Boolean,
) {
    private var authorized = !activeApps || exit?.confirmsDeath(previous) == true
    private val ambiguous = exit?.ambiguous == true
    val effective get() = if (requested == BackgroundPolicy.Always && !authorized) BackgroundPolicy.Scheduled else requested

    fun stickyRestart() {
        if (!ambiguous) authorized = true
    }

    fun choose(policy: BackgroundPolicy) {
        requested = policy
        authorized = policy == BackgroundPolicy.Always
    }
}

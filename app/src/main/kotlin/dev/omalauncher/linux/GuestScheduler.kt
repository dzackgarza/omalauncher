package dev.omalauncher.linux

import android.content.Context
import android.provider.Settings
import android.util.Log
import dev.omalauncher.LinuxWakeJob
import dev.omalauncher.storage.LauncherData
import java.io.File
import java.io.IOException
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

internal data class WakeEvent(val observed: Long, val next: Long, val pending: Int) {
    val idle get() = pending == 0 && (next == 0L || next > observed)

    fun updateRegistration(registered: Long?, consumed: Boolean, replace: (Long?) -> Unit) {
        val target = when {
            !idle && registered != null && registered <= observed -> registered
            !idle -> 0L
            next > 0 -> next
            else -> null
        }
        if (consumed || registered != target) replace(target)
    }

    companion object {
        fun parse(line: String): WakeEvent {
            val fields = line.split(' ')
            require(fields.size == 4 && fields[0] == "OMALAUNCHER_WAKE_V1")
            val event = WakeEvent(fields[1].toLong(), fields[2].toLong(), fields[3].toInt())
            require(event.observed > 0 && event.next in 0..Long.MAX_VALUE / 1000 && event.pending >= 0)
            return event
        }
    }
}

internal class WakeDispatch(private val finish: (Boolean) -> Unit) {
    private var reconciled = false
    private var ended = false

    fun signal() {
        reconciled = true
    }

    fun accept(event: WakeEvent): Boolean {
        if (ended || !reconciled || !event.idle) return false
        ended = true
        finish(false)
        return true
    }

    fun cancel(retry: Boolean) {
        if (ended) return
        ended = true
        if (retry) finish(true)
    }
}

class GuestScheduler(
    private val context: Context,
    private val proot: Proot,
    private val scope: CoroutineScope,
) {
    enum class Status { Starting, Ready, Unavailable }

    private val state = MutableStateFlow(Status.Unavailable)
    val status = state.asStateFlow()
    private var process: Process? = null
    private var dispatch: WakeDispatch? = null
    private var listening = false
    private var restoring = false
    private var finishing = false
    private var last: WakeEvent? = null
    private var clockChanged = false
    private val busy get() = dispatch != null

    fun restore(timeChanged: Boolean) {
        clockChanged = clockChanged || timeChanged
        if (busy || finishing) return
        restoring = true
        register(0, clockChanged)
    }

    internal fun begin(wake: WakeDispatch): Boolean {
        if (busy) return false
        restoring = false
        dispatch = wake
        return true
    }

    internal fun current(wake: WakeDispatch) = dispatch === wake

    internal fun interrupt(wake: WakeDispatch): Boolean {
        if (dispatch !== wake) return false
        wake.cancel(false)
        dispatch = null
        listening = false
        return true
    }

    fun cancel() {
        listening = false
        restoring = false
        clockChanged = false
        dispatch?.cancel(false)
        dispatch = null
        LinuxWakeJob.cancel(context)
    }

    private fun register(epoch: Long, timeChanged: Boolean = false) {
        try {
            LinuxWakeJob.register(context, epoch, timeChanged)
        } catch (failure: RuntimeException) {
            restoring = false
            state.value = Status.Unavailable
            Log.e(TAG, "Cannot register fcron wake", failure)
        }
    }

    private fun publish(consumed: Boolean) {
        val event = last ?: return
        if (!listening || busy || finishing) return
        val registered = LinuxWakeJob.registered(context)
        if (restoring && registered == 0L) return
        if (clockChanged) {
            restore(timeChanged = true)
            return
        }
        event.updateRegistration(registered, consumed) { epoch ->
            if (epoch == null) LinuxWakeJob.cancel(context) else register(epoch)
        }
    }

    private fun receive(child: Process, line: String) {
        if (process !== child || !listening) return
        if (line.isEmpty()) {
            dispatch?.signal()
            return
        }
        val event = WakeEvent.parse(line)
        Log.i(TAG, line)
        state.value = Status.Ready
        last = event
        if (dispatch?.accept(event) == true) {
            dispatch = null
            finishing = true
            scope.launch {
                finishing = false
                if (process === child) publish(consumed = true)
            }
        } else {
            publish(consumed = false)
        }
    }

    private fun launch(timeChanged: Boolean): Process {
        val prefs = LauncherData.prefs(context)
        val boot = Settings.Global.getInt(context.contentResolver, Settings.Global.BOOT_COUNT)
        val prefix = "/usr/local/lib/omalauncher-fcron-3.4.1"
        check(proot.hostFile("$prefix/sbin/fcron").isFile)
        val previous = prefs.getInt(BOOT, -1)
        if (previous != boot) {
            val marker = File(proot.rootfs, "run/fcron.reboot")
            check(previous == -1 || !marker.exists() || marker.delete())
            check(prefs.edit().putInt(BOOT, boot).commit())
        }
        val clock = if (timeChanged) "export OMALAUNCHER_TIME_CHANGED=1;" else ""
        return proot.process(
            "set -e; USER=\$(id -un); export USER OMALAUNCHER_WAKE_V1=1; $clock " +
                "test /usr/local/bin/fcrontab -ef $prefix/bin/fcrontab; " +
                "$prefix/sbin/fcron -V 2>&1 | grep -qx OMALAUNCHER_WAKE_V1; " +
                "exec $prefix/sbin/fcron -f -y -c /etc/fcron/fcron.conf",
            fakeRoot = false,
        ).redirectErrorStream(false).start()
    }

    suspend fun start(timeChanged: Boolean = false) {
        val resetClock = timeChanged || (busy && clockChanged)
        if (resetClock) clockChanged = false
        if (resetClock || (!listening && process != null)) stop()
        if (process != null && listening) {
            publish(consumed = false)
            return
        }
        state.value = Status.Starting
        listening = true
        val child = try {
            withContext(Dispatchers.IO) { launch(resetClock) }
        } catch (failure: Exception) {
            failed(failure)
            return
        }
        process = child
        scope.launch(Dispatchers.IO) {
            child.errorStream.bufferedReader().useLines { lines -> lines.forEach { Log.i(TAG, it) } }
        }
        scope.launch(Dispatchers.IO) {
            val failure = runCatching {
                child.inputStream.bufferedReader().use { reader ->
                    while (true) {
                        val line = reader.readLine() ?: break
                        withContext(Dispatchers.Main) { receive(child, line) }
                    }
                }
                error("fcron exited ${child.waitFor()}")
            }.exceptionOrNull()
            withContext(Dispatchers.Main) {
                if (process === child && failure != null) failed(failure)
            }
        }
        scope.launch {
            delay(10_000)
            if (process === child && last == null) failed(IllegalStateException("Missing fcron wake record"))
        }
    }

    suspend fun wake() {
        val child = process ?: return
        if (!listening || !busy) return
        try {
            withContext(Dispatchers.IO) {
                child.outputStream.write(10)
                child.outputStream.flush()
            }
        } catch (failure: Exception) {
            if (process === child) failed(failure)
        }
    }

    suspend fun failed(failure: Throwable) {
        Log.e(TAG, "Scheduler unavailable", failure)
        dispatch?.cancel(true)
        dispatch = null
        stop()
    }

    suspend fun stop(interrupt: Boolean = false) {
        state.value = Status.Unavailable
        last = null
        listening = false
        val child = process ?: return
        process = null
        withContext(Dispatchers.IO) {
            if (!interrupt) {
                try {
                    child.outputStream.close()
                } catch (failure: IOException) {
                    Log.w(TAG, "Cannot close fcron control pipe", failure)
                }
            }
            if (child.isAlive && (interrupt || !child.waitFor(5, TimeUnit.SECONDS))) killTree(child)
            child.waitFor()
        }
    }

    private companion object {
        const val TAG = "guest-fcron"
        const val BOOT = "fcron_boot"
    }
}

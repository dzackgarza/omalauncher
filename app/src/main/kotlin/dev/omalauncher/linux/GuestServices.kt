package dev.omalauncher.linux

import android.util.Log
import java.io.File
import java.util.concurrent.TimeUnit
import kotlin.concurrent.thread
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow

class GuestServices(private val proot: Proot) {
    enum class Status { Starting, Ready, Unavailable }

    private val state = MutableStateFlow(Status.Unavailable)
    val status = state.asStateFlow()
    private var worker: Thread? = null
    private var process: Process? = null

    @Synchronized
    fun start() {
        if (worker != null || !File(proot.launcherConfig, "services").isDirectory) return
        state.value = Status.Starting
        worker = thread(start = false, name = TAG, isDaemon = true) { supervise() }
        worker?.start()
    }

    private fun supervise() {
        var backoff = 1000L
        while (true) {
            val child = synchronized(this) {
                if (worker !== Thread.currentThread()) return
                runCatching {
                    proot.process(
                        "USER=\$(id -un) || exit 1; export USER; exec /usr/bin/s6-svscan -d 3 $DIRECTORY 3>&1 1>&2",
                        fakeRoot = false,
                    ).redirectErrorStream(false).start()
                }.onFailure { Log.e(TAG, "Cannot start guest services", it) }.getOrNull().also { process = it }
            }
            if (child != null) {
                thread(name = "s6-output", isDaemon = true) {
                    runCatching { child.errorStream.bufferedReader().useLines { lines -> lines.forEach { Log.i(TAG, it) } } }
                        .onFailure { Log.w(TAG, "Cannot read supervisor output", it) }
                }
                val ready = runCatching { child.inputStream.use { it.read() == 10 } }.getOrDefault(false)
                synchronized(this) {
                    if (process === child && ready && child.isAlive) {
                        state.value = Status.Ready
                        backoff = 1000L
                    }
                }
                Log.i(TAG, "s6-svscan exited ${child.waitFor()}")
            }
            synchronized(this) {
                if (worker !== Thread.currentThread()) return
                process = null
                state.value = Status.Unavailable
                if (child != null) killTree(child)
            }
            Thread.sleep(backoff)
            backoff = (backoff * 2).coerceAtMost(60_000L)
        }
    }

    @Synchronized
    fun stop() {
        worker = null
        state.value = Status.Unavailable
        val child = process ?: return
        process = null
        if (child.isAlive) {
            runCatching {
                val control = proot.process("exec /usr/bin/s6-svscanctl -t $DIRECTORY", fakeRoot = false).start()
                if (!control.waitFor(5, TimeUnit.SECONDS)) killTree(control)
                if (child.waitFor(5, TimeUnit.SECONDS)) return
            }.onFailure { Log.w(TAG, "Cannot stop guest services gracefully", it) }
        }
        killTree(child)
    }

    companion object {
        private const val TAG = "guest-services"
        private const val DIRECTORY = "/root/.config/omalauncher/services"
    }
}

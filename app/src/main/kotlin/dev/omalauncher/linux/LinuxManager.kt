package dev.omalauncher.linux

import android.content.Context
import android.provider.Settings
import android.util.Log
import dev.omalauncher.upgrade.writeAtomically
import java.io.File
import java.util.TimeZone
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

internal class LinuxManager(
    private val context: Context,
    private val proot: Proot,
    private val scope: CoroutineScope,
    private val activation: () -> Long,
    private val changed: (Deadlines) -> Unit,
    private val restart: suspend () -> Unit,
) {
    private val legacy = GuestServices(proot)
    private val state = MutableStateFlow(GuestServices.Status.Unavailable)
    val status = state.asStateFlow()
    private var session: ManagerSession? = null
    private var legacyStarted = false
    private var server = false
    private var backoff = 1000L
    var deadlines: Deadlines? = null
        private set
    val installed get() = proot.guestFile(PATH)?.isFile == true
    val running get() = session != null

    init {
        scope.launch { legacy.status.collect { if (legacyStarted) state.value = it } }
    }

    private val localtime = File(proot.runtimeDir, "manager-localtime")

    suspend fun updateZone() = withContext(Dispatchers.IO) {
        val zone = proot.guestFs.host("/usr/share/zoneinfo/${TimeZone.getDefault().id}")
        writeAtomically(localtime, zone.readBytes())
    }

    suspend fun start(continuous: Boolean): ManagerSession? {
        session?.let {
            if (server != continuous) {
                server = continuous
                state.value = GuestServices.Status.Starting
                it.request("mode", continuous)
            }
            return it
        }
        if (!installed) {
            if (continuous && !legacyStarted) {
                legacyStarted = true
                withContext(Dispatchers.IO) { legacy.start() }
            }
            return null
        }
        if (legacyStarted) stop(false)
        server = continuous
        state.value = GuestServices.Status.Starting
        val mode = if (continuous) "continuous" else "finite"
        updateZone()
        val child = withContext(Dispatchers.IO) {
            val boot = Settings.Global.getInt(context.contentResolver, Settings.Global.BOOT_COUNT)
            proot.process(
                "unset TZ; USER=\$(id -un) || exit 1; export USER; exec $PATH --mode=$mode --boot-id=$boot --activation-id=${activation()} --host-wake",
                fakeRoot = false,
            ).apply {
                command().addAll(1, listOf("-b", "${localtime.path}:/etc/localtime!"))
            }.redirectErrorStream(false).start()
        }
        val current = ManagerSession(child)
        session = current
        scope.launch {
            try {
                current.read({ report ->
                    if (session === current) {
                        if (server == report.continuous) state.value = GuestServices.Status.Ready
                        backoff = 1000L
                        deadlines = report.deadlines
                        changed(report.deadlines)
                    }
                }, { Log.i(TAG, it) })
            } catch (failure: Exception) {
                Log.e(TAG, "Guest manager failed", failure)
            } finally {
                if (session === current) {
                    session = null
                    state.value = GuestServices.Status.Unavailable
                    withContext(Dispatchers.IO) { killTree(child) }
                    delay(backoff)
                    backoff = (backoff * 2).coerceAtMost(60_000L)
                    if (session == null) restart()
                }
            }
        }
        return current
    }

    suspend fun cancel() {
        session?.request("cancel")
    }

    suspend fun stop(explicit: Boolean) {
        if (legacyStarted) {
            legacyStarted = false
            withContext(Dispatchers.IO) { legacy.stop() }
        }
        val current = session
        session = null
        deadlines = null
        state.value = GuestServices.Status.Unavailable
        try {
            current?.stop(if (explicit) "shutdown" else "sleep")
        } catch (failure: Exception) {
            Log.w(TAG, "Guest manager stopped without confirmation", failure)
        }
    }

    companion object {
        private const val PATH = "/usr/local/libexec/oma-initd"
        private const val TAG = "oma-initd"
    }
}

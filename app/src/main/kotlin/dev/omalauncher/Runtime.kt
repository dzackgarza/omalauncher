package dev.omalauncher

import android.app.ActivityManager
import android.os.Build
import android.os.PowerManager
import android.content.ComponentCallbacks
import android.content.Context
import android.content.res.Configuration
import android.content.Intent
import android.util.Log
import android.view.KeyEvent
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.toArgb
import androidx.core.content.edit
import androidx.core.net.toUri
import dev.omalauncher.linux.AGENTS
import dev.omalauncher.linux.Agent
import dev.omalauncher.linux.AgentStore
import dev.omalauncher.linux.AudioBridge
import dev.omalauncher.linux.Bootstrap
import dev.omalauncher.linux.BackgroundPolicy
import dev.omalauncher.linux.GuestServices
import dev.omalauncher.linux.LinuxExit
import dev.omalauncher.linux.LinuxAuthorization
import dev.omalauncher.linux.LinuxManager
import dev.omalauncher.linux.EDIT_COMMAND
import dev.omalauncher.linux.FILES_COMMAND
import dev.omalauncher.linux.TERMINAL_COMMAND
import dev.omalauncher.linux.VOICE_COMMAND
import dev.omalauncher.linux.Gpu
import dev.omalauncher.linux.LinuxApp
import dev.omalauncher.linux.LinuxDns
import dev.omalauncher.linux.LinuxState
import dev.omalauncher.linux.OpenBridge
import dev.omalauncher.linux.PhoneBridge
import dev.omalauncher.linux.ComputerLink
import dev.omalauncher.linux.DeviceSync
import dev.omalauncher.linux.Pacman
import dev.omalauncher.linux.Proot
import dev.omalauncher.linux.SessionBus
import dev.omalauncher.linux.SystemUpdates
import dev.omalauncher.linux.LauncherFont
import dev.omalauncher.linux.TerminalFont
import dev.omalauncher.linux.bundledIcons
import dev.omalauncher.linux.defaultApps
import dev.omalauncher.linux.rootFlags
import dev.omalauncher.linux.matches
import dev.omalauncher.linux.run
import dev.omalauncher.linux.shellQuote
import dev.omalauncher.theme.Style
import dev.omalauncher.theme.StyleStore
import dev.omalauncher.theme.ThemeStore
import dev.omalauncher.ui.home.Gestures
import dev.omalauncher.ui.KeyboardBridge
import dev.omalauncher.ui.settings.SettingsPage
import dev.omalauncher.voice.Speaker
import dev.omalauncher.voice.VoiceSession
import dev.omalauncher.ui.home.TerminalTiles
import dev.omalauncher.ui.terminal.TerminalWindows
import dev.omalauncher.terminal.TerminalLibrary
import dev.omalauncher.ui.WindowManager
import dev.omalauncher.ui.bitmapMask
import dev.omalauncher.ui.Palette
import dev.omalauncher.ui.decodeImageIcon
import dev.omalauncher.ui.decodeSvgIcon
import dev.omalauncher.upgrade.Provisioner
import dev.omalauncher.wayland.AndroidClipboard
import dev.omalauncher.wayland.GuestImages
import dev.omalauncher.wayland.OutputInfo
import dev.omalauncher.wayland.WaylandServer
import dev.omalauncher.wayland.XdgToplevel
import dev.omalauncher.widgets.Shortcut
import dev.omalauncher.widgets.WidgetEngine
import dev.omalauncher.widgets.WidgetSpec
import dev.omalauncher.widgets.app
import dev.omalauncher.widgets.lang.Program
import dev.omalauncher.widgets.runtime.Dictation
import dev.omalauncher.widgets.runtime.PhoneLocation
import dev.omalauncher.widgets.runtime.PhoneCalendar
import dev.omalauncher.widgets.runtime.NotificationDots
import kotlinx.coroutines.CoroutineExceptionHandler
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import java.io.File
import java.util.concurrent.ConcurrentHashMap
import kotlin.concurrent.thread
import dev.omalauncher.apps.AndroidAppCatalog
import dev.omalauncher.apps.AppUsage
import dev.omalauncher.apps.androidAppKey
import dev.omalauncher.apps.androidShortcutKey
import dev.omalauncher.linux.LinuxAppCatalog
import dev.omalauncher.storage.LauncherData
import dev.omalauncher.storage.PhoneFolders

class Runtime(
    private val context: Context,
) {
    val proot = Proot(context)
    val wm = WindowManager()
    val server = WaylandServer(proot.waylandSocket.path, wm).also { wm.server = it }
    private val guestImages = GuestImages(context, File(proot.tmpDir, "clipboard"), proot::guestPath)
    val keyboard = KeyboardBridge(wm, guestImages)
    val terminals = TerminalTiles(this)
    val style = StyleStore(context)
    val terminalFont = TerminalFont(proot, style)
    val launcherFont = LauncherFont(proot, style, context.resources).also { it.restore() }
    val gestures = Gestures(context, style)
    val linuxApps = LinuxAppCatalog(context, proot)
    val androidApps = AndroidAppCatalog(context)
    val usage = AppUsage(context)
    val themes = ThemeStore(context, proot, style, isLinux = { linux }, onConfigChanged = ::syncGuest)
    private val audio = AudioBridge(proot)
    private val sessionBus = SessionBus(proot)
    private val lifecycle = Mutex()
    private val openBridge = OpenBridge(context, proot, onOpenFiles = ::openFiles, onOpenVoice = ::openVoice, onEdit = ::edit)
    val agents = AgentStore(proot, text = { id, arg -> context.getString(id, arg) }, onChanged = ::syncGuest)
    val pacman = Pacman(context, proot)
    val widgets = WidgetEngine(context, proot, this)

    val dictation = Dictation(context)

    val location = PhoneLocation(context)

    val calendar = PhoneCalendar(context)

    val phoneFolders = PhoneFolders(context)

    private val phoneBridge by lazy { PhoneBridge(context, proot, location, calendar, { widgets.airpods }, phoneFolders, { computerLink }, { deviceSync }, scope) }

    val computerLink: ComputerLink by lazy { ComputerLink(context, proot, widgets, themes, scope, { deviceSync.devices.isNotEmpty() }).also { it.onPauseChanged = { deviceSync.pauseChanged() } } }

    val deviceSync: DeviceSync by lazy { DeviceSync(context, proot, { computerLink.phoneId }, { computerLink.paused }, scope) }

    val speaker = Speaker(context)

    private val voiceSession = lazy { VoiceSession(context, proot, agents, speaker) }
    val voice by voiceSession

    init {
        agents.release = { agent -> voiceSession.isInitialized() && voice.release(agent.bin) }
    }
    val updates = SystemUpdates(proot, pacman, agents)

    val launcherUpdates = LauncherUpdates(context)

    val announcements = dev.omalauncher.net.Announcements(context)
    val gitHubStars = dev.omalauncher.net.GitHubStars(context)
    val hallOfFame = dev.omalauncher.ui.settings.HallOfFamePosts(context)
    val gpu = Gpu(context, proot, pacman)

    private val dns = LinuxDns(context, proot.rootfs)

    private val launcherFiles = Provisioner(proot.filesDir, LauncherData.LAUNCHER_MANIFEST, listOf(widgets::managed, style::managed))

    private val provisioner: Provisioner =
        Provisioner(
            proot.filesDir,
            LauncherData.GUEST_MANIFEST,
            listOf(
                { defaultApps(proot.applications) },
                { rootFlags(proot.home) },
                { bundledIcons(context, proot.home) },
                openBridge::managed,
                { phoneBridge.managed() },
                { computerLink.managed() },
                { deviceSync.managed() },
                proot::managed,
                pacman::managed,
                agents::managed,
                themes::managed,
                widgets::guestManaged,
            ),
        )
    val bootstrap = Bootstrap(context, proot, agents, pacman, provisioner)

    private val scope =
        CoroutineScope(SupervisorJob() + Dispatchers.Main + CoroutineExceptionHandler { _, e -> Log.e(TAG, "background job failed", e) })

    val terminalWindows = TerminalWindows(proot, scope)
    private var started = false
    private var prepared = false
    private var guestReady = false

    private val prefs = LauncherData.prefs(context)

    var launcherReady by mutableStateOf(prefs.getBoolean(SETUP_DONE, false) || bootstrap.wanted)
        private set

    private var linux by mutableStateOf(false)

    val linuxRunning get() = linux

    private var linuxJob: Job? = null

    var linuxStopped by mutableStateOf(prefs.getBoolean(LINUX_STOPPED, false))
        private set

    private val authorization = readPolicy()
    var backgroundPolicy by mutableStateOf(authorization.effective)
        private set

    private var foreground = false
    var interactive = false
        private set
    private val wakeLock = context.getSystemService(PowerManager::class.java)
        .newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "Omalauncher:Linux")
    var awake by mutableStateOf(false)
        private set
    var serviceFailed by mutableStateOf(false)
        private set

    private fun readPolicy(): LinuxAuthorization {
        val policy = BackgroundPolicy.valueOf(prefs.getString(POLICY, null) ?: BackgroundPolicy.Off.name)
        val activeApps = Build.VERSION.SDK_INT >= 33
        val previous = prefs.getString(MARKER, null)
        val exit = if (Build.VERSION.SDK_INT >= 33 && policy == BackgroundPolicy.Always && !linuxStopped) {
            val records = runCatching {
                context.getSystemService(ActivityManager::class.java).getHistoricalProcessExitReasons(null, 0, 0).map {
                    LinuxExit.observed(it.processName, it.timestamp, it.reason, it.description, it.processStateSummary)
                }
            }.onFailure { Log.w(TAG, "Cannot read Linux exit history", it) }.getOrDefault(emptyList())
            LinuxExit.latest(records, context.applicationInfo.processName, prefs.getLong(CONSUMED, 0), prefs.getLong(CHOSEN, 0))
        } else null
        val requested = if (exit?.ambiguous == true) policy else policy.afterExit(exit, linuxStopped)
        prefs.edit(commit = true) {
            remove(MARKER)
            if (exit != null) {
                putString(POLICY, requested.name)
                putLong(CONSUMED, exit.timestamp)
            }
        }
        return LinuxAuthorization(requested, previous, exit, activeApps)
    }

    private fun markAuthorized() {
        if (Build.VERSION.SDK_INT < 33 || backgroundPolicy != BackgroundPolicy.Always || linuxStopped) return
        val marker = java.util.UUID.randomUUID().toString()
        runCatching {
            context.getSystemService(ActivityManager::class.java).setProcessStateSummary(marker.encodeToByteArray())
            prefs.edit(commit = true) { putString(MARKER, marker) }
        }.onFailure { Log.w(TAG, "Cannot mark authorized Linux process", it) }
    }

    fun stickyRestart() {
        if (linuxStopped || !existingGuest()) return
        authorization.stickyRestart()
        backgroundPolicy = authorization.effective
        markAuthorized()
    }

    fun chooseBackground(policy: BackgroundPolicy) {
        prefs.edit(commit = true) {
            putString(POLICY, policy.name)
            putLong(CHOSEN, System.currentTimeMillis())
            remove(MARKER)
        }
        authorization.choose(policy)
        backgroundPolicy = authorization.effective
        markAuthorized()
        updatePower()
        if (policy == BackgroundPolicy.Off) cancelWakes()
        if (linuxStopped || !bootstrap.isInstalled) return
        setService(interactive || continuous || alarmActive)
        if (interactive && linux) {
            scope.launch {
                lifecycle.withLock {
                    startSupervisor()
                    if (scheduled) manager.deadlines?.let { wakes.publish(it, force = true) }
                }
            }
        } else if (!continuous) stopHeadless()
    }

    val continuous get() = backgroundPolicy.restore(bootstrap.isInstalled, linuxStopped)
    private val scheduled get() = backgroundPolicy != BackgroundPolicy.Off && bootstrap.isInstalled && !linuxStopped

    private fun existingGuest(): Boolean {
        if (linuxStopped || !proot.rootfs.isDirectory) return false
        return bootstrap.isInstalled || (bootstrap.state.value == LinuxState.Checking && bootstrap.installedWhileStopped())
    }

    fun canRestore() = backgroundPolicy == BackgroundPolicy.Always && existingGuest()

    fun restoreLinux() {
        if (canRestore()) setService(true)
        refreshTimers(clock = false)
    }

    fun refreshTimers(clock: Boolean) {
        if (!existingGuest() || !scheduled || !manager.installed) return
        if (manager.running) {
            scope.launch {
                lifecycle.withLock {
                    if (!scheduled) return@withLock
                    if (!manager.running) {
                        wakes.refresh(clock)
                        return@withLock
                    }
                    wakes.permissionsChanged()
                    if (clock) manager.updateZone()
                    manager.start(interactive || (continuous && foreground))?.request(if (clock) "clock" else "reconcile")
                }
            }
        } else wakes.refresh(clock)
    }

    internal val wakes = LinuxWakes(context, prefs)
    private val manager = LinuxManager(context, proot, scope, { prefs.getLong(ACTIVATION, 0) }, { deadlines ->
        if (scheduled) wakes.publish(deadlines)
    }, {
        lifecycle.withLock { if (guestReady && !linuxStopped) restoreManager() }
    })
    val supervisorStatus = manager.status
    private val dispatches = mutableMapOf<String, Job>()
    private var alarmToken: String? = null
    val alarmActive get() = alarmToken != null

    fun startWake(token: String, clock: Boolean, finish: (Boolean) -> Unit): Boolean {
        if (!existingGuest() || !scheduled || !manager.installed || !wakes.begin(token)) return false
        dispatch(token, clock) { retry -> wakes.finish(token, retry) { finish(retry) } }
        return true
    }

    fun startAlarm(token: String): Boolean {
        if (!existingGuest() || !scheduled || !manager.installed || !wakes.consumeAlarm(token)) return false
        if (alarmActive) return false
        val lock = context.getSystemService(PowerManager::class.java)
            .newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "Omalauncher:Timer")
        lock.acquire(120_000L)
        alarmToken = token
        dispatch(token, false) {
            if (lock.isHeld) lock.release()
            alarmToken = null
            if (!interactive && !continuous) setService(false)
        }
        return true
    }

    private fun dispatch(token: String, clock: Boolean, complete: (Boolean) -> Unit) {
        var retry = false
        val task = scope.launch(start = CoroutineStart.LAZY) {
            try {
                val work = lifecycle.withLock {
                    if (!scheduled || !manager.installed) return@launch
                    prepareGuest()
                    if (!scheduled) return@launch
                    val session = withContext(NonCancellable) {
                        manager.start(interactive || (continuous && foreground))
                    } ?: return@launch
                    if (clock) manager.updateZone()
                    session.request(if (clock) "clock" else "reconcile")
                }
                if (alarmToken == token) {
                    if (withTimeoutOrNull(110_000) { work.await() } == null) {
                        retry = true
                        if (dispatches.size == 1) lifecycle.withLock { manager.cancel() }
                    }
                } else work.await()
            } catch (failure: Exception) {
                if (failure !is CancellationException) {
                    Log.e(TAG, "Linux timer dispatch failed", failure)
                    retry = scheduled
                }
            }
        }
        dispatches[token] = task
        task.invokeOnCompletion {
            if (dispatches.remove(token, task)) {
                complete(retry)
                stopHeadless()
            }
        }
        task.start()
    }

    fun interruptWake(token: String): Boolean {
        val dispatch = dispatches.remove(token) ?: return false
        dispatch.cancel()
        val retry = scheduled && manager.installed
        wakes.finish(token, retry) {}
        if (dispatches.isEmpty()) scope.launch {
            lifecycle.withLock {
                if (dispatches.isEmpty() && scheduled) manager.cancel()
            }
            stopHeadless()
        }
        return retry
    }

    private fun cancelWakes() {
        wakes.publish(null)
        dispatches.values.toList().forEach { it.cancel() }
    }

    fun foregroundChanged(active: Boolean, failed: Boolean = false) {
        foreground = active
        serviceFailed = failed
        updatePower()
        if (interactive) return
        if (!active) {
            stopHeadless()
        } else if (continuous) {
            scope.launch {
                lifecycle.withLock {
                    if (interactive || !continuous || !foreground) return@withLock
                    prepareGuest()
                    startSupervisor()
                    if (!continuous && !interactive) setService(false)
                }
            }
        }
    }

    private fun stopHeadless() {
        scope.launch {
            lifecycle.withLock {
                if (!linuxStopped && !interactive && !(continuous && foreground) && dispatches.isEmpty()) {
                    if (scheduled && manager.installed && guestReady) manager.start(false)
                    else manager.stop(true)
                }
            }
        }
    }

    private fun updatePower() {
        val hold = backgroundPolicy.keepAwake(
            bootstrap.isInstalled,
            linuxStopped,
            foreground && !serviceFailed,
            supervisorStatus.value == GuestServices.Status.Ready,
        )
        if (hold && !wakeLock.isHeld) wakeLock.acquire()
        if (!hold && wakeLock.isHeld) wakeLock.release()
        awake = wakeLock.isHeld
    }

    private fun saveStopped(stopped: Boolean) {
        linuxStopped = stopped
        prefs.edit(commit = true) {
            putBoolean(LINUX_STOPPED, stopped)
            if (stopped) putLong(ACTIVATION, prefs.getLong(ACTIVATION, 0) + 1)
        }
        updatePower()
    }

    init {
        proot.stopped = linuxStopped
        markAuthorized()
        scope.launch { supervisorStatus.collect { updatePower() } }
        if (launcherReady) prefs.edit { putBoolean(SETUP_DONE, true) }
        scope.launch {
            bootstrap.state.collect { state ->
                when (state) {
                    LinuxState.Installed -> ShareInActivity.listedInShareSheet(context, true)
                    LinuxState.NotInstalled, LinuxState.Removing -> ShareInActivity.listedInShareSheet(context, false)
                    else -> Unit
                }
            }
        }
        themes.loadPalette()
        style.onExternalChange = { old, new ->
            val changed = new.changed(old)
            if (Style.THEME.key in changed || Style.BACKGROUND.key in changed) scope.launch { themes.followStyle() }
        }
        scope.launch {
            snapshotFlow { style.style[Style.TERMINAL_FONT] to style.style[Style.TERMINAL_TEXT] }.drop(1).collect { terminalFont.write() }
        }
        scope.launch {
            snapshotFlow { style.style[Style.FONT] }.drop(1).collect { launcherFont.apply() }
        }
        androidApps.iconsFirst = {
            usage.recent.take(20).filter { it.startsWith("a:") }.mapTo(HashSet()) { it.substringAfter(':') } + widgets.shortcuts.items.mapNotNull(::androidKeyOf)
        }
        androidApps.iconPack = style.style[Style.ICON_PACK]
        scope.launch {
            snapshotFlow { style.style[Style.ICON_PACK] }.drop(1).collect { androidApps.iconPack = it }
        }
        keyboard.onShortcut = { code ->
            when (code) {
                KeyEvent.KEYCODE_ENTER -> true.also { terminal(null, "Terminal") }
                KeyEvent.KEYCODE_W -> wm.focused?.let { wm.close(it) } != null
                else -> false
            }
        }
        wm.created = { window -> if (followsTerminalFont(window.appId)) terminalFont.track(window) }
        wm.focusGained = { window -> wm.zoom(window, terminalFont.catchUp(window)) }
        wm.openAppWindow = { handle ->
            val window = wm.windowByHandle(handle)
            val name = window?.let { displayName(it.appId, it.title) }
            openWindowTask(name, agentOf(window?.appId.orEmpty(), name), "omarchy://window/$handle")
        }
    }

    private fun openWindowTask(
        name: String?,
        agent: Agent?,
        uri: String,
    ) {
        val activity =
            when (name) {
                "Terminal" -> "TerminalWindow"
                "btop" -> "BtopWindow"
                else -> agent?.windowAlias ?: "LinuxWindowActivity"
            }
        InstantActivity.startInstantly(
            context,
            Intent()
                .setClassName(context, "dev.omalauncher.$activity")
                .setData(uri.toUri())
                .addFlags(Intent.FLAG_ACTIVITY_NEW_DOCUMENT or Intent.FLAG_ACTIVITY_MULTIPLE_TASK),
        )
    }

    fun start() {
        if (started) return
        started = true
        androidApps.start()
        scope.launch {
            withContext(Dispatchers.IO) {
                launcherFiles.sync()
                agents.load()
            }
            if (bootstrap.wanted) scope.launch { linuxApps.refresh() } else linuxApps.listed = true
            widgets.start()
            themes.load()
            style.start()
            if (launcherReady) scope.launch { themes.ensureRelease() }
            when {
                !bootstrap.wanted -> bootstrap.run()
                linuxStopped -> bootstrap.installedWhileStopped()
                else -> runLinux { bootstrap.run() }
            }
        }
    }

    fun finishWelcome() {
        prefs.edit { putBoolean(SETUP_DONE, true) }
        launcherReady = true
        scope.launch { themes.ensureRelease() }
    }

    fun installLinux(agents: List<Agent>) = runLinux { bootstrap.install(agents) }

    fun retryLinux() = if (linuxStopped) startLinux() else runLinux { bootstrap.run() }

    fun cancelLinux() {
        val install = linuxJob
        if (!bootstrap.cancel()) return
        linuxJob =
            scope.launch {
                install?.cancel()
                withContext(Dispatchers.IO) { proot.killAll() }
                install?.join()
                bootstrap.remove()
                setService(false)
            }
    }

    private fun runLinux(work: suspend () -> Unit) {
        if (linuxJob?.isActive == true) return
        linuxJob = scope.launch { withService(work) }
    }

    private suspend fun withService(work: suspend () -> Unit) {
        if (linuxStopped) return
        interactive = true
        val sticky = continuous
        setService(true)
        lifecycle.withLock {
            if (linuxStopped) return
            prepareGuest(work)
            startSupervisor()
            if (!sticky && continuous) setService(true)
            if (bootstrap.isInstalled && !linuxStopped) onLinuxReady() else setService(false)
        }
    }

    private suspend fun prepareGuest(work: (suspend () -> Unit)? = null) {
        withContext(Dispatchers.IO) {
            if (!prepared) {
                proot.killAll()
                proot.prepare()
                prepared = true
            }
        }
        if (work != null && !linux) work()
        if (!guestReady) {
            if (!bootstrap.isInstalled || linuxStopped) return
            withContext(Dispatchers.IO) {
                proot.procShim.start()
                dns.start()
            }
            guestReady = true
        }
    }

    private suspend fun restoreManager() {
        if (interactive || (continuous && foreground)) startSupervisor()
        else if (scheduled && manager.installed) manager.start(false)
    }

    private suspend fun startSupervisor() {
        if (backgroundPolicy.supervise(bootstrap.isInstalled, linuxStopped, interactive, foreground)) {
            try {
                manager.start(true)
            } catch (failure: Exception) {
                Log.e(TAG, "Cannot start Linux services", failure)
                manager.stop(false)
            }
        }
    }

    fun stopLinux() {
        if (linuxStopped || !bootstrap.isInstalled) return
        saveStopped(true)
        cancelWakes()
        val before = linuxJob
        linuxJob =
            scope.launch {
                before?.join()
                linux = false
                widgets.linuxChanged(false)
                audio.stop()
                sessionBus.stop()
                computerLink.linuxChanged(false)
                deviceSync.linuxChanged(false)
                lifecycle.withLock {
                    manager.stop(true)
                    withContext(Dispatchers.IO) {
                        proot.stop()
                    }
                    guestReady = false
                }
                setService(false)
            }
    }

    fun startLinux() {
        if (!linuxStopped) return
        val before = linuxJob
        linuxJob =
            scope.launch {
                before?.join()
                if (!linuxStopped || !bootstrap.isInstalled) return@launch
                saveStopped(false)
                proot.stopped = false
                authorization.choose(authorization.requested)
                backgroundPolicy = authorization.effective
                markAuthorized()
                withService { bootstrap.run() }
            }
    }

    fun removeLinux() {
        if (!bootstrap.isInstalled || linuxJob?.isActive == true) return
        saveStopped(true)
        cancelWakes()
        chooseBackground(BackgroundPolicy.Off)
        linuxJob =
            scope.launch {
                linux = false
                launcherFont.forget()
                widgets.linuxChanged(false)
                audio.stop()
                sessionBus.stop()
                computerLink.linuxChanged(false)
                deviceSync.linuxChanged(false)
                lifecycle.withLock {
                    manager.stop(true)
                    withContext(Dispatchers.IO) {
                        proot.killAll()
                    }
                    bootstrap.remove()
                    guestReady = false
                    prepared = false
                }
                withContext(Dispatchers.IO) {
                    updates.forget()
                    agents.load()
                }
                gpu.turnOff()
                linuxApps.clear()
                setService(false)
                saveStopped(false)
                proot.stopped = false
            }
    }

    private fun setService(on: Boolean) {
        if (!on) interactive = false
        serviceFailed = runCatching { LinuxService.set(context, on) }
            .onFailure { Log.w(TAG, "cannot start the service", it) }.isFailure
        if (serviceFailed) updatePower()
    }

    private fun syncGuest() {
        if (linux) provisioner.sync()
    }

    private var servicesStarted = false

    private suspend fun onLinuxReady() {
        if (linux) return
        if (!servicesStarted) {
            servicesStarted = true
            updateOutput()
            val clipboard = AndroidClipboard(context, guestImages, server::clipboardChanged)
            synchronized(server) { server.selection.system = clipboard }
            context.registerComponentCallbacks(
                object : ComponentCallbacks {
                    override fun onConfigurationChanged(newConfig: Configuration) = updateOutput()

                    @Deprecated("Deprecated in Java")
                    override fun onLowMemory() = Unit
                },
            )
            withContext(Dispatchers.IO) {
                server.start()
                openBridge.start()
                phoneBridge.start()
            }
        } else {
            terminalFont.write()
        }
        linux = true
        scope.launch { launcherFont.apply() }
        scope.launch { refreshApps() }
        themes.renderGuest()
        withContext(Dispatchers.IO) {
            provisioner.sync()
            audio.start()
            sessionBus.start()
            synchronized(server) { server.input.setKeymap(proot.keymap.path) }
            agents.load()
        }
        widgets.linuxChanged(true)
        computerLink.linuxChanged(true)
        deviceSync.linuxChanged(true)
        refreshApps()
        withContext(Dispatchers.IO) { updates.load() }
        scope.launch {
            bootstrap.runBacklog()
            updates.check()
        }
        scope.launch { gpu.recheck() }
    }

    fun setGpu(on: Boolean) {
        if (!linux) return
        if (on) scope.launch { gpu.turnOn() } else gpu.turnOff()
    }

    fun checkUpdates() {
        if (linux) scope.launch { updates.check(force = true) }
        launcherUpdates.check(force = true)
    }

    fun updateSystem() {
        scope.launch {
            updates.updateAll()
            refreshApps()
        }
    }

    private fun updateOutput() {
        val metrics = context.resources.displayMetrics
        val mmPerPx = 25.4f / metrics.xdpi
        val scale = outputScale()
        server.updateOutput(
            OutputInfo(
                metrics.widthPixels,
                metrics.heightPixels,
                scale,
                (metrics.widthPixels * mmPerPx).toInt(),
                (metrics.heightPixels * mmPerPx).toInt(),
            ),
        )
        terminalFont.update(metrics.density, context.resources.configuration.fontScale, scale, metrics.widthPixels)
    }

    private fun outputScale() =
        context.resources.displayMetrics.density
            .toInt()
            .coerceIn(1, 4)

    fun retryUpdates() {
        if (linux) scope.launch { bootstrap.runBacklog() }
    }

    private var screens = 0

    fun screenStarted() {
        if (screens++ == 0) proot.procShim.setActive(true)
        if (linux) scope.launch { updates.check() }
    }

    fun screenStopped() {
        screens = (screens - 1).coerceAtLeast(0)
        if (screens == 0) proot.procShim.setActive(false)
    }

    val appsListed get() = androidApps.listed && linuxApps.listed && widgets.allLoaded

    suspend fun refreshApps() {
        if (linux) linuxApps.refresh()
    }

    fun shortcutIcon(
        shortcut: Shortcut,
        mono: Boolean,
    ): ImageBitmap? {
        androidKeyOf(shortcut)?.let { return if (mono) androidApps.masks[it] else androidApps.icons[it] }
        shortcut.owl?.let { file -> return widgets.specs.app(file)?.let { owlIcon(it, mono) } }
        val id = shortcut.linux?.id ?: return null
        return if (mono) linuxApps.masks[id] else linuxApps.icons[id]
    }

    private val owlIcons = mutableStateMapOf<Pair<String, Int>, Pair<ImageBitmap, ImageBitmap>>()

    private val owlIconsAsked = ConcurrentHashMap.newKeySet<Pair<String, Int>>()

    fun owlIcon(
        spec: WidgetSpec,
        mono: Boolean,
    ): ImageBitmap? {
        val program = spec.program ?: return null
        val key = program.iconKey ?: return null
        val accent = Palette.accent.toArgb()
        val drawn =
            owlIcons[key to accent] ?: run {
                if (owlIconsAsked.add(key to accent)) {
                    scope.launch {
                        val icon = withContext(Dispatchers.Default) { drawOwlIcon(program, accent) } ?: return@launch
                        owlIcons[key to accent] = icon
                        owlIcons.keys.removeAll { it.first == key && it.second != accent }
                        owlIconsAsked.removeAll { it.first == key && it.second != accent }
                    }
                }
                owlIcons.entries.firstOrNull { it.key.first == key }?.value
            }
        return if (mono) drawn?.second else drawn?.first
    }

    suspend fun drawOwlIcons(specs: List<WidgetSpec>) {
        val accent = Palette.accent.toArgb()
        val programs = specs.mapNotNull { it.program }.filter { p -> p.iconKey.let { it != null && owlIconsAsked.add(it to accent) } }
        val drawn = withContext(Dispatchers.Default) { programs.map { p -> async { p.iconKey!! to drawOwlIcon(p, accent) } }.awaitAll() }
        for ((key, icon) in drawn) if (icon != null) owlIcons[key to accent] = icon
    }

    private fun drawOwlIcon(
        program: Program,
        accent: Int,
    ): Pair<ImageBitmap, ImageBitmap>? {
        val size = (52 * context.resources.displayMetrics.density).toInt()
        val image = program.iconImage
        val bmp = if (image != null) decodeImageIcon(image, size) else decodeSvgIcon(program.icon!!, size, accent)
        return bmp?.let { it.asImageBitmap() to bitmapMask(it).asImageBitmap() }
    }

    fun shortcutLabel(shortcut: Shortcut) =
        androidKeyOf(shortcut)?.let { androidApps.labels[it] }
            ?: shortcut.owl?.let { widgets.specs.app(it)?.name }
            ?: shortcut.label

    fun hasDot(shortcut: Shortcut) =
        shortcut.component?.let { NotificationDots.has(it.packageName, shortcut.profile) }
            ?: shortcut.androidShortcut?.let { NotificationDots.has(it.packageName, shortcut.profile, it.id) }
            ?: false

    private fun androidKeyOf(shortcut: Shortcut) =
        shortcut.component?.let { androidApps.pinned(it, shortcut.profile)?.key ?: androidAppKey(it, shortcut.profile) }
            ?: shortcut.androidShortcut?.let { androidShortcutKey(it, shortcut.profile) }

    private val launchedNames = ConcurrentHashMap<String, String>()

    private val launchedAgents = ConcurrentHashMap<String, Agent>()

    private fun followsTerminalFont(appId: String) =
        when {
            appId == "foot" -> true
            launchedNames.containsKey(appId) -> !terminalFont.hasOwnSize(appId)
            appId.startsWith(TerminalTiles.APP_ID_PREFIX) -> !terminals.hasOwnFont(appId)
            else -> false
        }

    fun terminal(
        command: String?,
        name: String,
        agent: Agent? = null,
    ) {
        if (!linux) {
            openSettings(SettingsPage.Linux)
            return
        }
        if (builtInTerminal) {
            val runs = agent ?: AGENTS.firstOrNull { it.name == name }
            val window = terminalWindows.add(command, name, runs, terminalFont.sizeOf(command))
            openWindowTask(name, runs, "omarchy://${TerminalWindows.HOST}/${window.id}")
            return
        }
        val slug = if (agent == null || agent.name == name) name else "${agent.bin} $name"
        val appId = "omarchy." + slug.lowercase().replace(Regex("[^a-z0-9]+"), "-").trim('-')
        launchedNames[appId] = name
        if (agent != null) launchedAgents[appId] = agent
        val args = command?.let { " -e bash -c " + shellQuote(it) }.orEmpty()
        launch("foot --app-id=$appId${terminalFont.optionFor(appId, command)}$args")
    }

    private val builtInTerminal get() = style.style[Style.TERMINAL_BUILT_IN] && TerminalLibrary.available

    fun open(shortcut: Shortcut) {
        shortcut.linux?.let { pinned -> launch(linuxApps.apps.firstOrNull { it.id == pinned.id } ?: pinned) }
        shortcut.component?.let { c -> androidApps.pinned(c, shortcut.profile)?.let(androidApps::open) ?: androidApps.open(c, shortcut.profile) }
        shortcut.androidShortcut?.let { androidApps.open(it, shortcut.profile) }
        shortcut.owl?.let(::openOwlApp)
    }

    fun launch(app: LinuxApp) {
        if (app.exec == FILES_COMMAND) return openFiles()
        if (app.exec == EDIT_COMMAND) return edit()
        if (app.exec == VOICE_COMMAND) return openVoice()
        if (app.terminal) return terminal(app.exec, app.name)
        if (app.exec == TERMINAL_COMMAND && builtInTerminal) return terminal(null, app.name)
        wm.appWindows
            .firstOrNull { (it.appId.isNotEmpty() && app.matches(it.appId)) || it.title.equals(app.name, ignoreCase = true) }
            ?.let { if (bringToFront(it)) return }
        launchApp(app.exec)
    }

    private fun bringToFront(window: XdgToplevel): Boolean {
        val handle = wm.handleOf(window) ?: return false
        val task =
            context.getSystemService(ActivityManager::class.java).appTasks.firstOrNull {
                runCatching { it.taskInfo?.baseIntent?.data?.lastPathSegment }.getOrNull() == handle
            } ?: return false
        return runCatching { task.moveToFront() }.isSuccess
    }

    fun displayName(
        appId: String,
        title: String,
    ): String {
        launchedNames[appId]?.let { return it }
        linuxApps.apps.firstOrNull { it.matches(appId) }?.let { return it.name }
        return title.ifEmpty { appId.ifEmpty { context.getString(R.string.home_linux_window) } }
    }

    fun agentOf(
        appId: String,
        name: String?,
    ): Agent? = launchedAgents[appId] ?: AGENTS.firstOrNull { it.name == name }

    fun iconNamed(name: String): ImageBitmap? = linuxApps.apps.firstOrNull { it.name == name }?.let { linuxApps.icons[it.id] }

    fun openSettings(
        page: SettingsPage = SettingsPage.Settings,
        homePage: Int? = null,
    ) {
        InstantActivity.startInstantly(context, SettingsActivity.intent(context, page, homePage))
    }

    fun openOwlApp(name: String) {
        if (widgets.isApp(name)) InstantActivity.startInstantly(context, OwlAppActivity.intent(context, name))
    }

    fun openVoice() {
        InstantActivity.startInstantly(context, Intent(context, VoiceActivity::class.java))
    }

    fun editByVoice(spec: WidgetSpec) {
        InstantActivity.startInstantly(context, VoiceActivity.edit(context, spec.file.name))
    }

    fun openFiles(path: String? = null) {
        InstantActivity.startInstantly(context, Intent(context, FilesActivity::class.java).putExtra(FilesActivity.EXTRA_PATH, path))
    }

    fun edit(
        path: String? = null,
        done: String? = null,
    ) {
        InstantActivity.startInstantly(context, EditorActivity.intent(context, path, done))
    }

    fun launch(
        command: String,
        onExit: () -> Unit = {},
    ) = start(command, keepChildren = false, onExit)

    fun launchApp(command: String) = start(command, keepChildren = true) {}

    private fun start(
        command: String,
        keepChildren: Boolean,
        onExit: () -> Unit,
    ) {
        if (!linux) {
            openSettings(SettingsPage.Linux)
            onExit()
            return
        }
        val name = LogText.command(command)
        Log.i(TAG, "launch: $name")
        thread(name = "guest-launch", isDaemon = true) {
            var lines = 0
            val code =
                runCatching {
                    proot.run("exec $command", keepChildren) {
                        lines++
                        if (BuildConfig.DEBUG) Log.i(TAG, "[${command.take(24)}] $it")
                    }
                }.getOrElse { -1 }
            Log.i(TAG, "exited $code: $name, $lines lines of output")
            onExit()
        }
    }

    companion object {
        private const val TAG = "runtime"
        private const val SETUP_DONE = "setup_done"
        private const val LINUX_STOPPED = "linux_stopped"
        private const val ACTIVATION = "linux_activation"
        private const val MARKER = "linux_authorized_process"
        private const val POLICY = "linux_background"
        private const val CONSUMED = "linux_exit_consumed"
        private const val CHOSEN = "linux_policy_chosen"
    }
}

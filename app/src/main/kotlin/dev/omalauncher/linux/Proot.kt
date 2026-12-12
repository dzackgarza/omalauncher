package dev.omalauncher.linux

import android.content.Context
import android.util.Log
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.core.content.edit
import dev.omalauncher.storage.LauncherData
import dev.omalauncher.storage.PhoneStorage
import dev.omalauncher.upgrade.Managed
import dev.omalauncher.upgrade.Policy
import java.io.File
import kotlin.concurrent.thread

class Proot(
    private val context: Context,
) {
    private val nativeDir = File(context.applicationInfo.nativeLibraryDir)
    val filesDir: File = context.filesDir
    val rootfs = File(filesDir, "arch")
    val tmpDir = File(filesDir, "tmp")

    val runtimeDir = File(filesDir, "xdg")
    val waylandSocket = File(runtimeDir, "wayland-0")
    val keymap = File(filesDir, "keymap.xkb")

    val home = File(rootfs, "root")
    val applications = File(home, ".local/share/applications")
    val launcherConfig = File(home, ".config/omalauncher")

    private val sysDir = File(filesDir, "sys")

    val procShim = ProcShim(File(filesDir, "proc"))

    @Volatile var graphicsEnv: List<String> = SOFTWARE_ENV

    private val prefs = LauncherData.prefs(context)

    var cpuPinning by mutableStateOf(prefs.getBoolean(CPU_PINNING, true))
        private set

    fun changeCpuPinning(on: Boolean) {
        cpuPinning = on
        prefs.edit { putBoolean(CPU_PINNING, on) }
    }

    @Volatile var stopped = false

    private val fastLaneSource = File(nativeDir, "libfastpath.so")
    private val fastLane = File(rootfs, FAST_LANE.removePrefix("/"))

    private val linkStore = File(rootfs, "var/lib/proot/l2s")

    private val dataBinds =
        listOf(
            "$GUEST_HOME/.local/share/omarchy" to LauncherData.omarchyDir(context),
            "$GUEST_HOME/.config/omalauncher/widgets" to LauncherData.widgetsDir(context),
            "$GUEST_HOME/.config/omalauncher/style" to LauncherData.styleDir(context),
            "$GUEST_HOME/.config/omalauncher/home" to LauncherData.homeDir(context),
            "$GUEST_HOME/.config/omarchy/themes" to LauncherData.userThemesDir(context),
            "$GUEST_HOME/.config/omarchy/backgrounds" to LauncherData.userBackgroundsDir(context),
        )

    private val cjkFont = File("/system/fonts/NotoSansCJK-Regular.ttc")

    private val fixedBinds = listOf("/tmp" to tmpDir, "/dev/shm" to tmpDir, GUEST_RUNTIME_DIR to runtimeDir) + dataBinds

    private val storageBinds = if (PhoneStorage.supported()) listOf(PhoneStorage.GUEST to PhoneStorage.root) else emptyList()

    private val binds = fixedBinds + storageBinds

    fun hostFile(guestPath: String): File {
        if (guestPath == GUEST_CJK_FONT && cjkFont.isFile) return cjkFont
        for ((guest, host) in binds) {
            if (guestPath == guest || guestPath.startsWith("$guest/")) return File(host, guestPath.removePrefix(guest).removePrefix("/"))
        }
        return File(rootfs, guestPath.removePrefix("/"))
    }

    private val visible by lazy { (listOf(rootfs) + binds.map { it.second }).map { it.canonicalFile } }

    fun guestVisible(real: File) = visible.any { real.startsWith(it) }

    private val storageMount get() = File(rootfs, PhoneStorage.GUEST.removePrefix("/"))

    val guestFs by lazy { GuestFs(::hostFile, ::guestVisible) }

    fun guestFile(guestPath: String): File? = runCatching { guestFs.host(guestPath) }.getOrNull()

    fun guestPath(host: File): String? {
        for ((guest, dir) in binds) {
            if (host.startsWith(dir)) return (guest + "/" + host.relativeTo(dir).path).trimEnd('/')
        }
        return if (host.startsWith(rootfs)) "/" + host.relativeTo(rootfs).path else null
    }

    fun prepare() {
        discardTmp()
        LauncherData.deleteTree(runtimeDir)
        runtimeDir.mkdirs()
        for ((guest, host) in dataBinds) {
            host.mkdirs()
            if (rootfs.isDirectory) File(rootfs, guest.removePrefix("/")).mkdirs()
        }
        if (rootfs.isDirectory) storageMount.let { if (PhoneStorage.supported()) it.mkdirs() else it.delete() }
        releasePacman()
        if (rootfs.isDirectory) {
            val stub = File(rootfs, GUEST_CJK_FONT.removePrefix("/"))
            if (cjkFont.isFile) {
                stub.parentFile?.mkdirs()
                stub.createNewFile()
            } else {
                stub.delete()
            }
        }
        for (sub in listOf("devices/system/cpu", "class", "block", "bus", "dev", "fs", "kernel")) File(sysDir, sub).mkdirs()
        File(rootfs, "usr/bin/bwrap").takeIf { it.isFile && it.length() == 0L }?.delete()
        File(filesDir, "bwrap-shim").delete()
    }

    private fun releasePacman() {
        File(rootfs, "var/lib/pacman/db.lck").delete()
        Pacman.dropUnfinished(File(rootfs, "var/lib/pacman/local")).takeIf { it.isNotEmpty() }?.let { Log.w("proot", "unfinished pacman entries dropped: $it") }
    }

    fun stop() {
        stopped = true
        killAll()
        releasePacman()
    }

    private val discardedTmp = File(filesDir, "tmp-discarded")

    private fun discardTmp() {
        discardedTmp.mkdirs()
        if (tmpDir.exists() && !tmpDir.renameTo(File(discardedTmp, System.nanoTime().toString()))) LauncherData.deleteTree(tmpDir)
        tmpDir.mkdirs()
        thread(name = "tmp-discard", isDaemon = true) {
            runCatching { LauncherData.deleteTree(discardedTmp) }.onFailure { Log.w("proot", "old /tmp", it) }
        }
    }

    fun managed(): List<Managed> =
        listOf(Managed.asset(context, "bwrap-shim.sh", File(rootfs, "usr/local/bin/bwrap"), Policy.Owned, executable = true)) +
            if (fastLaneSource.isFile) listOf(Managed(fastLane, Policy.Owned) { fastLaneSource.readBytes() }) else emptyList()

    private fun command(
        script: String,
        keepChildren: Boolean,
        fakeRoot: Boolean,
    ): List<String> {
        return listOf(File(nativeDir, "libproot.so").path) +
            (if (keepChildren) emptyList() else listOf("--kill-on-exit")) +
            listOf("--link2symlink") +
            (if (fakeRoot) listOf("-0") else emptyList()) +
            listOf("-r", rootfs.path) +
            procShim.binds.flatMap { (guest, host) -> listOf("-b", "${host.path}:$guest") } +
            listOf(
                "-b", "/dev",
                "-b", "/proc",
                "-b", "${sysDir.path}:/sys",
                "-b", "/sys/devices/system/cpu",
            ) + (if (cjkFont.isFile) listOf("-b", "${cjkFont.path}:$GUEST_CJK_FONT") else emptyList()) +
            binds.flatMap { (guest, host) -> listOf("-b", "${host.path}:$guest") } +
            listOf(
                "-w", GUEST_HOME,
                "/usr/bin/env", "-i",
                "HOME=$GUEST_HOME",
                "USER=root",
                "LANG=C.UTF-8",
                "TZ=${java.util.TimeZone.getDefault().id}",
                "TERM=xterm-256color",
                "PATH=/usr/local/sbin:/usr/local/bin:/usr/bin:/usr/sbin:/root/.local/bin:/root/.local/share/mise/shims",
                "MISE_NPM_PACKAGE_MANAGER=npm",
                "DISABLE_AUTOUPDATER=1",
                "OPENCODE_DISABLE_AUTOUPDATE=1",
                "GROK_DISABLE_AUTOUPDATER=1",
                "BROWSER=xdg-open",
                "EDITOR=$EDIT_COMMAND",
                "VISUAL=$EDIT_COMMAND",
                "XDG_RUNTIME_DIR=$GUEST_RUNTIME_DIR",
                "DBUS_SESSION_BUS_ADDRESS=${SessionBus.ADDRESS}",
                "WAYLAND_DISPLAY=${waylandSocket.name}",
                "XDG_SESSION_TYPE=wayland",
                "GDK_BACKEND=wayland",
                "QT_QPA_PLATFORM=wayland",
                "MOZ_ENABLE_WAYLAND=1",
                "SDL_VIDEODRIVER=wayland",
            ) + graphicsEnv +
            (if (cpuPinning && fastLane.isFile) listOf("LD_PRELOAD=$FAST_LANE") else emptyList()) +
            listOf("/bin/sh", "-c", script)
    }

    fun killAll() {
        val proot = File(nativeDir, "libproot.so").path
        val loader = File(nativeDir, "libproot-loader.so").path
        for (dir in File("/proc").listFiles().orEmpty()) {
            val pid = dir.name.toIntOrNull() ?: continue
            val argv0 = runCatching { File(dir, "cmdline").readBytes().takeWhile { it != 0.toByte() }.toByteArray().decodeToString() }.getOrNull()
            val exe = runCatching { android.system.Os.readlink(File(dir, "exe").path) }.getOrNull()
            if (argv0 == proot || exe == loader) runCatching { android.system.Os.kill(pid, android.system.OsConstants.SIGKILL) }
        }
    }

    fun process(
        script: String,
        keepChildren: Boolean = false,
        fakeRoot: Boolean = true,
    ): ProcessBuilder {
        if (stopped) throw java.io.IOException("Linux is stopped")
        return ProcessBuilder(command(script, keepChildren, fakeRoot)).apply {
            environment().apply {
                clear()
                put("PROOT_LOADER", File(nativeDir, "libproot-loader.so").path)
                put("PROOT_TMP_DIR", tmpDir.path)
                put("LD_LIBRARY_PATH", nativeDir.path)
                if (rootfs.isDirectory && (linkStore.isDirectory || linkStore.mkdirs())) put("PROOT_L2S_DIR", linkStore.canonicalPath)
                if (!cpuPinning) {
                    put("PROOT_HOME_CPU", "off")
                    put("PROOT_FASTPATH", "off")
                }
            }
            redirectErrorStream(true)
        }
    }

    fun ptyCommand(script: String): Pair<List<String>, List<String>> {
        val builder = process(script)
        return builder.command() to builder.environment().map { (name, value) -> "$name=$value" }
    }

    companion object {
        private const val CPU_PINNING = "proot_cpu_pinning"

        const val GUEST_HOME = "/root"

        const val GUEST_DOWNLOADS = "$GUEST_HOME/Downloads"

        const val GUEST_RUNTIME_DIR = "/run/user/0"

        private const val FAST_LANE = "/usr/local/lib/libfastpath.so"

        private const val GUEST_CJK_FONT = "/usr/share/fonts/android/NotoSansCJK-Regular.ttc"
    }
}

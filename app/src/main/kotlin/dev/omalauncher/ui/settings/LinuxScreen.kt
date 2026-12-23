package dev.omalauncher.ui.settings

import dev.omalauncher.ui.LocalPanelScrollEnd
import android.Manifest
import android.content.Intent
import android.os.Build
import android.os.PowerManager
import android.provider.Settings
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.BasicText
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import dev.omalauncher.Runtime
import dev.omalauncher.R
import dev.omalauncher.linux.AGENTS
import dev.omalauncher.linux.BackgroundPolicy
import dev.omalauncher.linux.GuestServices
import dev.omalauncher.ui.BelowAnchorStart
import dev.omalauncher.ui.ChoicePopup
import dev.omalauncher.linux.JobState
import dev.omalauncher.linux.LinuxState
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.File
import java.io.IOException
import java.nio.file.FileVisitResult
import java.nio.file.Files
import java.nio.file.Path
import java.nio.file.SimpleFileVisitor
import java.nio.file.attribute.BasicFileAttributes
import dev.omalauncher.system.hasPermission
import dev.omalauncher.ui.BracketAction
import dev.omalauncher.ui.JobLog
import dev.omalauncher.ui.Mono
import dev.omalauncher.ui.OverlayPanel
import dev.omalauncher.ui.Palette
import dev.omalauncher.ui.ReadingWidth
import dev.omalauncher.ui.TextSize
import dev.omalauncher.ui.card
import dev.omalauncher.ui.passesKeys
import dev.omalauncher.ui.takesPassedKeys

@Composable
fun LinuxScreen(
    runtime: Runtime,
    onDismiss: () -> Unit,
) {
    val state by runtime.bootstrap.state.collectAsState()
    OverlayPanel(stringResource(R.string.linux_title), onDismiss, contentWidth = ReadingWidth, scrollsUnderBars = true) {
        Column(Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(LocalPanelScrollEnd.current).padding(horizontal = 4.dp)) {
            when (val s = state) {
                LinuxState.Checking -> BasicText(stringResource(R.string.settings_checking), style = Mono.copy(color = Palette.muted))
                LinuxState.NotInstalled -> InstallOffer(runtime)
                is LinuxState.Installing, is LinuxState.Failed -> LinuxProgress(s, runtime.bootstrap.chosenAgents, runtime::retryLinux, runtime::cancelLinux.takeIf { runtime.bootstrap.cancellable })
                LinuxState.Installed -> Installed(runtime)
                LinuxState.Removing -> BasicText(stringResource(R.string.linux_removing), style = Mono.copy(color = Palette.accent))
            }
        }
    }
}

@Composable
fun rememberLinuxInstall(runtime: Runtime): (List<String>) -> Unit {
    val context = LocalContext.current
    val ask = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) {}
    return { bins ->
        runtime.installLinux(AGENTS.filter { it.bin in bins })
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            !context.hasPermission(Manifest.permission.POST_NOTIFICATIONS)
        ) {
            ask.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
    }
}

@Composable
private fun InstallOffer(runtime: Runtime) {
    var picked by rememberSaveable { mutableStateOf(listOf(AGENTS.first().bin)) }
    val install = rememberLinuxInstall(runtime)
    BasicText(stringResource(R.string.linux_offer_title), style = Mono.copy(fontSize = TextSize.Large))
    Spacer(Modifier.height(8.dp))
    BasicText(
        stringResource(R.string.linux_offer_body),
        style = Mono.copy(color = Palette.muted, fontSize = TextSize.Small),
    )
    Spacer(Modifier.height(16.dp))
    PrimaryButton(if (picked.isEmpty()) stringResource(R.string.linux_install) else pluralStringResource(R.plurals.linux_install_with_agents, picked.size, picked.size), Modifier.takesPassedKeys().passesKeys()) {
        install(picked)
    }
    Spacer(Modifier.height(24.dp))
    AgentPicker(picked) { bin -> picked = if (bin in picked) picked - bin else picked + bin }
}

@Composable
private fun Installed(runtime: Runtime) {
    var size by remember { mutableStateOf<Long?>(null) }
    LaunchedEffect(Unit) { size = withContext(Dispatchers.IO) { diskUsage(runtime.proot.rootfs) } }
    var confirm by remember { mutableStateOf(false) }
    Row(
        Modifier.card(),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            BasicText(stringResource(R.string.linux_arch), style = Mono.copy(fontSize = TextSize.Item))
            BasicText(
                stringResource(R.string.linux_installed_size, size?.let(::formatSize) ?: stringResource(R.string.linux_measuring)),
                style = Mono.copy(color = Palette.muted, fontSize = TextSize.Small),
            )
        }
    }
    Spacer(Modifier.height(8.dp))
    RunningRow(runtime)
    if (runtime.gpu.supported && !runtime.linuxStopped) {
        Spacer(Modifier.height(8.dp))
        GpuRow(runtime)
    }
    Spacer(Modifier.height(8.dp))
    CpuPinningRow(runtime)
    Spacer(Modifier.height(16.dp))
    val ask = remember { FocusRequester() }
    val cancel = remember { FocusRequester() }
    if (!confirm) {
        BracketAction(stringResource(R.string.linux_remove), Palette.red, Modifier.focusRequester(ask).passesKeys(cancel)) { confirm = true }
    } else {
        Column(
            Modifier.card(),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            BasicText(stringResource(R.string.linux_remove_ask), style = Mono.copy(color = Palette.red))
            BasicText(
                stringResource(R.string.linux_remove_body),
                style = Mono.copy(color = Palette.muted, fontSize = TextSize.Small),
            )
            Row {
                BracketAction(stringResource(R.string.linux_remove_confirm), Palette.red, Modifier.passesKeys(), runtime::removeLinux)
                BracketAction(stringResource(R.string.linux_cancel), Palette.muted, Modifier.focusRequester(cancel).passesKeys(ask)) { confirm = false }
            }
        }
    }
}

@Composable
private fun RunningRow(runtime: Runtime) {
    val stopped = runtime.linuxStopped
    val running = runtime.linuxRunning
    var asked by remember { mutableStateOf(false) }
    val confirm = asked && running && !stopped
    Column(Modifier.card(), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                BasicText(stringResource(R.string.linux_session_title), style = Mono.copy(fontSize = TextSize.Item))
                val status =
                    when {
                        stopped -> R.string.linux_session_stopped
                        running -> R.string.linux_session_running
                        else -> R.string.linux_session_starting
                    }
                BasicText(
                    stringResource(status),
                    style = Mono.copy(color = if (running) Palette.green else Palette.muted, fontSize = TextSize.Small),
                )
            }
            val passed = Modifier.takesPassedKeys().passesKeys()
            when {
                stopped -> BracketAction(stringResource(R.string.linux_start), Palette.accent, passed, runtime::startLinux)
                running && !confirm -> BracketAction(stringResource(R.string.linux_stop), Palette.red, passed) { asked = true }
            }
        }
        BackgroundSettings(runtime)
        if (confirm) {
            BasicText(stringResource(R.string.linux_stop_ask), style = Mono.copy(color = Palette.red))
            BasicText(
                stringResource(R.string.linux_stop_body),
                style = Mono.copy(color = Palette.muted, fontSize = TextSize.Small),
            )
            Row {
                BracketAction(stringResource(R.string.linux_stop_confirm), Palette.red, Modifier.takesPassedKeys().passesKeys()) {
                    asked = false
                    runtime.stopLinux()
                }
                BracketAction(stringResource(R.string.linux_cancel), Palette.muted, Modifier.passesKeys()) { asked = false }
            }
        }
    }
}

@Composable
private fun BackgroundSettings(runtime: Runtime) {
    val context = LocalContext.current
    val policy = runtime.backgroundPolicy
    val supervisor by runtime.supervisorStatus.collectAsState()
    var open by remember { mutableStateOf(false) }
    var restricted by remember { mutableStateOf(false) }
    LifecycleResumeEffect(Unit) {
        runtime.wakes.permissionsChanged()
        restricted = !context.getSystemService(PowerManager::class.java).isIgnoringBatteryOptimizations(context.packageName)
        onPauseOrDispose {}
    }
    val labels = listOf(
        stringResource(R.string.linux_background_off),
        stringResource(R.string.linux_background_scheduled),
        stringResource(R.string.linux_background_always),
    )
    val label: (BackgroundPolicy) -> String = { labels[it.ordinal] }
    Row(verticalAlignment = Alignment.CenterVertically) {
        BasicText(stringResource(R.string.linux_background), Modifier.weight(1f), style = Mono.copy(fontSize = TextSize.Item))
        Box {
            BracketAction(label(policy), Palette.accent, Modifier.takesPassedKeys().passesKeys()) { open = true }
            if (open) {
                ChoicePopup(BackgroundPolicy.entries, policy, BelowAnchorStart, { open = false }, runtime::chooseBackground, label)
            }
        }
    }
    if (runtime.linuxStopped) return
    val status = when {
        policy == BackgroundPolicy.Off -> R.string.linux_no_restore
        policy == BackgroundPolicy.Scheduled && runtime.wakes.available -> R.string.linux_scheduler_active
        policy == BackgroundPolicy.Scheduled -> R.string.linux_scheduler_unavailable
        runtime.serviceFailed -> R.string.linux_backend_unavailable
        supervisor == GuestServices.Status.Starting || (!runtime.linuxRunning && !runtime.awake) -> R.string.linux_session_starting
        !runtime.awake -> R.string.linux_backend_unavailable
        restricted -> R.string.linux_power_restricted
        else -> R.string.linux_backend_active
    }
    BasicText(stringResource(status), style = Mono.copy(color = Palette.muted, fontSize = TextSize.Small))
    if (policy == BackgroundPolicy.Always && !runtime.wakes.available) {
        BasicText(stringResource(R.string.linux_scheduler_unavailable), style = Mono.copy(color = Palette.muted, fontSize = TextSize.Small))
    }
    if (runtime.wakes.denied && Build.VERSION.SDK_INT >= 31) {
        BasicText(stringResource(R.string.linux_alarm_denied), style = Mono.copy(color = Palette.muted, fontSize = TextSize.Small))
        BracketAction(stringResource(R.string.linux_alarm_settings), Palette.accent, Modifier.passesKeys()) {
            context.startActivity(Intent(Settings.ACTION_REQUEST_SCHEDULE_EXACT_ALARM, android.net.Uri.fromParts("package", context.packageName, null)))
        }
    }
    if (policy == BackgroundPolicy.Always && restricted) {
        BracketAction(stringResource(R.string.linux_battery_settings), Palette.accent, Modifier.passesKeys()) {
            context.startActivity(Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS))
        }
    }
}

@Composable
private fun GpuRow(runtime: Runtime) {
    val gpu = runtime.gpu
    val state = gpu.state
    val status =
        when {
            state is JobState.Working -> stringResource(R.string.linux_job_working, stringResource(state.action))
            gpu.active -> stringResource(R.string.linux_gpu_on, gpu.device ?: "GPU")
            gpu.wanted && state is JobState.Failed -> stringResource(R.string.linux_gpu_off_failed)
            gpu.wanted -> stringResource(R.string.linux_gpu_waiting)
            state is JobState.Failed -> stringResource(R.string.linux_gpu_failed)
            else -> stringResource(R.string.linux_gpu_offer, gpu.driverLabel)
        }
    Column(Modifier.card()) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                BasicText(stringResource(R.string.linux_gpu_title), style = Mono.copy(fontSize = TextSize.Item))
                BasicText(
                    status,
                    style = Mono.copy(color = if (gpu.active) Palette.green else Palette.muted, fontSize = TextSize.Small),
                )
            }
            val passed = Modifier.takesPassedKeys().passesKeys()
            when {
                state is JobState.Working -> {}
                gpu.wanted -> {
                    if (state is JobState.Failed) BracketAction(stringResource(R.string.linux_retry), Palette.accent, passed) { runtime.setGpu(true) }
                    BracketAction(stringResource(R.string.linux_gpu_turn_off), Palette.red, passed) { runtime.setGpu(false) }
                }
                else -> BracketAction(stringResource(R.string.linux_gpu_turn_on), Palette.accent, passed) { runtime.setGpu(true) }
            }
        }
        JobLog(state)
    }
}

@Composable
private fun CpuPinningRow(runtime: Runtime) {
    val proot = runtime.proot
    val on = proot.cpuPinning
    Row(Modifier.card(), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) {
            BasicText(stringResource(R.string.linux_cpu_pinning_title), style = Mono.copy(fontSize = TextSize.Item))
            BasicText(
                stringResource(if (on) R.string.linux_cpu_pinning_on else R.string.linux_cpu_pinning_off),
                style = Mono.copy(color = if (on) Palette.green else Palette.muted, fontSize = TextSize.Small),
            )
        }
        val passed = Modifier.takesPassedKeys().passesKeys()
        if (on) {
            BracketAction(stringResource(R.string.linux_gpu_turn_off), Palette.red, passed) { proot.changeCpuPinning(false) }
        } else {
            BracketAction(stringResource(R.string.linux_gpu_turn_on), Palette.accent, passed) { proot.changeCpuPinning(true) }
        }
    }
}

private fun diskUsage(dir: File): Long {
    var total = 0L
    runCatching {
        Files.walkFileTree(
            dir.toPath(),
            object : SimpleFileVisitor<Path>() {
                override fun visitFile(
                    file: Path,
                    attrs: BasicFileAttributes,
                ): FileVisitResult {
                    if (attrs.isRegularFile) total += attrs.size()
                    return FileVisitResult.CONTINUE
                }

                override fun visitFileFailed(
                    file: Path,
                    exc: IOException,
                ) = FileVisitResult.CONTINUE
            },
        )
    }
    return total
}

private fun formatSize(bytes: Long): String =
    if (bytes >= 1L shl 30) "%.1f GB".format(bytes / (1L shl 30).toDouble()) else "${bytes shr 20} MB"

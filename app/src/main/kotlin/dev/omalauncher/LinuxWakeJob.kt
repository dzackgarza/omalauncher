package dev.omalauncher

import android.Manifest
import android.app.AlarmManager
import android.app.PendingIntent
import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.SharedPreferences
import android.os.Build
import android.os.PersistableBundle
import android.os.UserManager
import android.util.Log
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.core.content.edit
import androidx.core.net.toUri
import dev.omalauncher.linux.Deadlines
import dev.omalauncher.system.declares
import java.util.UUID

private const val TOKEN = "linux_wake_job"
private const val CLOCK = "linux_clock"
private const val ALARM = "linux_alarm"
private const val SLOT = "linux_slot"
private const val FIRST = 0x4f4d41

internal fun wakeMillis(usec: Long) = usec / 1000 + if (usec % 1000 > 0) 1 else 0

internal class WakeSlot(private val arm: (Long?) -> Unit) {
    private var desired: Long? = null
    private var executing: String? = null
    val busy get() = executing != null

    fun publish(deadline: Long?) {
        desired = deadline
        if (!busy) arm(deadline)
    }

    fun begin(token: String): Boolean {
        if (busy) return false
        executing = token
        return true
    }

    fun finish(token: String, retry: Boolean, complete: () -> Unit) {
        if (token != executing) return
        complete()
        executing = null
        if (!retry) arm(desired)
    }
}

class LinuxWakeJob : JobService() {
    private val runtime get() = (application as App).runtime

    override fun onStartJob(params: JobParameters): Boolean {
        if (!getSystemService(UserManager::class.java).isUserUnlocked) return false
        val token = params.extras.getString(TOKEN) ?: return false
        return runtime.startWake(token, params.extras.getBoolean(CLOCK)) { jobFinished(params, it) }
    }

    override fun onStopJob(params: JobParameters): Boolean {
        val token = params.extras.getString(TOKEN) ?: return false
        return runtime.interruptWake(token)
    }
}

internal class LinuxWakes(private val context: Context, private val prefs: SharedPreferences) {
    private val jobs = context.getSystemService(JobScheduler::class.java)
    private val alarms = context.getSystemService(AlarmManager::class.java)
    private val slot = WakeSlot(::register)
    private var clockChanged = false
    private var latest: Deadlines? = null
    var denied by mutableStateOf(false)
        private set
    var available by mutableStateOf(false)
        private set

    private fun register(deadline: Long?) {
        val previous = prefs.getInt(SLOT, FIRST)
        val old = prefs.getString(TOKEN, null)
        if (deadline == null) {
            if (old != null) jobs.cancel(previous)
            prefs.edit(commit = true) { remove(TOKEN) }
            return
        }
        val id = if (previous == FIRST) FIRST + 1 else FIRST
        val token = UUID.randomUUID().toString()
        val extras = PersistableBundle().apply {
            putString(TOKEN, token)
            putBoolean(CLOCK, clockChanged)
            putLong("usec", deadline)
        }
        val job = JobInfo.Builder(id, ComponentName(context, LinuxWakeJob::class.java))
            .setPersisted(true)
            .setExtras(extras)
            .setMinimumLatency((wakeMillis(deadline) - System.currentTimeMillis()).coerceAtLeast(0))
            .build()
        if (jobs.schedule(job) != JobScheduler.RESULT_SUCCESS) {
            available = false
            Log.e("linux-wake", "Android refused Linux wake")
            return
        }
        prefs.edit(commit = true) {
            putString(TOKEN, token)
            putInt(SLOT, id)
        }
        if (old != null) jobs.cancel(previous)
        clockChanged = false
    }

    fun begin(token: String) = token == prefs.getString(TOKEN, null) && slot.begin(token)

    fun finish(token: String, retry: Boolean, complete: () -> Unit) {
        slot.finish(token, retry) {
            if (!retry) prefs.edit(commit = true) { remove(TOKEN) }
            complete()
        }
    }

    fun refresh(clock: Boolean) {
        latest = null
        clockChanged = clock || clockChanged
        slot.publish(0L)
    }

    fun exactAllowed() = Build.VERSION.SDK_INT < 31 ||
        (context.declares(Manifest.permission.SCHEDULE_EXACT_ALARM) && alarms.canScheduleExactAlarms())

    private fun alarm(token: String) = PendingIntent.getForegroundService(
        context, 0,
        Intent(context, LinuxService::class.java).setData("oma-wake:$token".toUri()),
        PendingIntent.FLAG_IMMUTABLE,
    )

    fun consumeAlarm(token: String): Boolean {
        if (token != prefs.getString(ALARM, null)) return false
        prefs.edit(commit = true) { remove(ALARM) }
        return true
    }

    fun publish(next: Deadlines?, force: Boolean = false) {
        val nextDenied = next?.wake != null && !exactAllowed()
        val missingAlarm = next?.wake != null && !nextDenied && !prefs.contains(ALARM)
        if (!force && !missingAlarm && next != null && next == latest && available && denied == nextDenied) return
        latest = next
        available = next != null
        denied = nextDenied
        slot.publish(next?.earliest)
        val old = prefs.getString(ALARM, null)
        if (old != null) {
            alarms.cancel(alarm(old))
            prefs.edit(commit = true) { remove(ALARM) }
        }
        val wake = next?.wake ?: return
        if (denied) return
        val token = UUID.randomUUID().toString()
        try {
            alarms.setExactAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, wakeMillis(wake), alarm(token))
            prefs.edit(commit = true) { putString(ALARM, token) }
        } catch (failure: SecurityException) {
            denied = true
            Log.w("linux-wake", "Exact wake denied", failure)
        }
    }

    fun permissionsChanged() {
        latest?.let { if (it.wake != null && denied == exactAllowed()) publish(it, force = true) }
    }
}

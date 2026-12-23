package dev.omalauncher

import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.ComponentName
import android.content.Context
import android.os.PersistableBundle
import dev.omalauncher.linux.WakeDispatch

class LinuxWakeJob : JobService() {
    private var active: WakeDispatch? = null
    private val runtime get() = (application as App).runtime

    override fun onStartJob(params: JobParameters): Boolean {
        val dispatch = WakeDispatch { retry ->
            active = null
            jobFinished(params, retry)
        }
        if (!runtime.dispatchWake(dispatch, params.extras.getBoolean(TIME_CHANGED))) return false
        active = dispatch
        return true
    }

    override fun onStopJob(params: JobParameters): Boolean {
        val dispatch = active ?: return false
        active = null
        return runtime.interruptWake(dispatch)
    }

    companion object {
        private const val ID = 0x464352
        private const val DEADLINE = "deadline"
        private const val TIME_CHANGED = "time_changed"

        internal fun cancel(context: Context) {
            context.getSystemService(JobScheduler::class.java).cancel(ID)
        }

        internal fun registered(context: Context) =
            context.getSystemService(JobScheduler::class.java).getPendingJob(ID)?.extras?.getLong(DEADLINE)

        internal fun register(context: Context, epoch: Long, timeChanged: Boolean) {
            val jobs = context.getSystemService(JobScheduler::class.java)
            val extras = PersistableBundle().apply {
                putLong(DEADLINE, epoch)
                putBoolean(TIME_CHANGED, timeChanged)
            }
            val job = JobInfo.Builder(ID, ComponentName(context, LinuxWakeJob::class.java))
                .setPersisted(true)
                .setExtras(extras)
                .setMinimumLatency((epoch * 1000 - System.currentTimeMillis()).coerceAtLeast(0))
                .build()
            check(jobs.schedule(job) == JobScheduler.RESULT_SUCCESS) { "Android rejected the fcron wake" }
        }
    }
}

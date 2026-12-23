package dev.omalauncher

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.os.UserManager

class LinuxBootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (!context.getSystemService(UserManager::class.java).isUserUnlocked) return
        val runtime = (context.applicationContext as App).runtime
        when (intent.action) {
            Intent.ACTION_BOOT_COMPLETED, Intent.ACTION_MY_PACKAGE_REPLACED -> runtime.restoreLinux()
            Intent.ACTION_TIME_CHANGED, Intent.ACTION_TIMEZONE_CHANGED -> runtime.restoreLinux(timeChanged = true)
        }
    }
}

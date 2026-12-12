package dev.omalauncher

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.os.UserManager

class LinuxBootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Intent.ACTION_BOOT_COMPLETED && intent.action != Intent.ACTION_MY_PACKAGE_REPLACED) return
        if (context.getSystemService(UserManager::class.java).isUserUnlocked) {
            (context.applicationContext as App).runtime.restoreLinux()
        }
    }
}

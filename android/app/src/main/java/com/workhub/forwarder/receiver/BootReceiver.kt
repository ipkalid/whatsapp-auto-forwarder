package com.workhub.forwarder.receiver

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.util.Log
import com.workhub.forwarder.data.AppPrefs
import com.workhub.forwarder.service.ForwarderService

class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val action = intent.action ?: return
        if (action != Intent.ACTION_BOOT_COMPLETED && action != Intent.ACTION_MY_PACKAGE_REPLACED) {
            return
        }

        val prefs = AppPrefs(context)
        if (!prefs.serviceEnabled) return

        runCatching {
            ForwarderService.start(context.applicationContext)
        }.onFailure { err ->
            Log.w(TAG, "Could not start ForwarderService on $action", err)
        }
    }

    companion object {
        private const val TAG = "BootReceiver"
    }
}

package com.workhub.forwarder.receiver

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.provider.Telephony
import android.util.Log
import com.workhub.forwarder.data.AppPrefs
import com.workhub.forwarder.data.PhoneUtils
import com.workhub.forwarder.data.SmsAggregator
import com.workhub.forwarder.data.SmsPart
import com.workhub.forwarder.service.ForwarderService

class SmsReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Telephony.Sms.Intents.SMS_RECEIVED_ACTION) return

        val prefs = AppPrefs(context)
        if (!prefs.serviceEnabled || !prefs.forwardSms) return
        if (!PhoneUtils.isValidInternationalPhone(prefs.targetPhone)) return

        val rawMessages = Telephony.Sms.Intents.getMessagesFromIntent(intent)
        if (rawMessages.isNullOrEmpty()) return

        val parts = rawMessages.mapNotNull { sms ->
            val body = sms.displayMessageBody ?: sms.messageBody ?: return@mapNotNull null
            SmsPart(
                sender = sms.displayOriginatingAddress ?: sms.originatingAddress ?: "Unknown",
                body = body,
                timestampMs = sms.timestampMillis,
            )
        }

        val aggregated = SmsAggregator.aggregate(parts)
        for (sms in aggregated) {
            runCatching {
                ForwarderService.enqueueSms(
                    context = context.applicationContext,
                    sender = sms.sender,
                    body = sms.body,
                    timestampMs = sms.timestampMs,
                )
            }.onFailure { err ->
                Log.e(TAG, "Failed to dispatch incoming SMS to ForwarderService", err)
            }
        }
    }

    companion object {
        private const val TAG = "SmsReceiver"
    }
}

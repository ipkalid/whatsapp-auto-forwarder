package com.workhub.forwarder.data

import android.content.Context
import android.content.SharedPreferences

class AppPrefs(context: Context) {
    private val prefs: SharedPreferences =
        context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    var targetPhone: String
        get() = prefs.getString(KEY_TARGET_PHONE, "") ?: ""
        set(value) = prefs.edit().putString(KEY_TARGET_PHONE, value.trim()).apply()

    var sourcePhone: String
        get() = prefs.getString(KEY_SOURCE_PHONE, "") ?: ""
        set(value) = prefs.edit().putString(KEY_SOURCE_PHONE, value.trim()).apply()

    var forwardSms: Boolean
        get() = prefs.getBoolean(KEY_FORWARD_SMS, true)
        set(value) = prefs.edit().putBoolean(KEY_FORWARD_SMS, value).apply()

    var forwardWhatsApp: Boolean
        get() = prefs.getBoolean(KEY_FORWARD_WHATSAPP, true)
        set(value) = prefs.edit().putBoolean(KEY_FORWARD_WHATSAPP, value).apply()

    var serviceEnabled: Boolean
        get() = prefs.getBoolean(KEY_SERVICE_ENABLED, true)
        set(value) = prefs.edit().putBoolean(KEY_SERVICE_ENABLED, value).apply()

    fun toEngineConfig(): EngineConfig = EngineConfig(
        targetPhone = targetPhone,
        forwardSms = forwardSms,
        forwardWhatsApp = forwardWhatsApp,
    )

    companion object {
        private const val PREFS_NAME = "workhub_forwarder_prefs"
        private const val KEY_TARGET_PHONE = "target_phone"
        private const val KEY_SOURCE_PHONE = "source_phone"
        private const val KEY_FORWARD_SMS = "forward_sms"
        private const val KEY_FORWARD_WHATSAPP = "forward_whatsapp"
        private const val KEY_SERVICE_ENABLED = "service_enabled"
    }
}

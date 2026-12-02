package com.workhub.forwarder.data

import kotlinx.serialization.Serializable

@Serializable
data class EngineConfig(
    val targetPhone: String = "",
    val forwardSms: Boolean = true,
    val forwardWhatsApp: Boolean = true,
)

@Serializable
data class LogEntry(
    val id: Long = 0,
    val source: String = "",
    val sender: String = "",
    val preview: String = "",
    val status: String = "",
    val attempts: Int = 0,
    val lastError: String = "",
    val createdAtMs: Long = 0,
    val updatedAtMs: Long = 0,
)

@Serializable
data class EngineStateSnapshot(
    val status: String = "stopped",
    val statusDetail: String = "Service stopped",
    val linkedPhone: String = "",
    val linkedJid: String = "",
    val pairingCode: String = "",
    val pairingExpiresAt: Long = 0,
    val targetPhone: String = "",
    val forwardSms: Boolean = true,
    val forwardWhatsApp: Boolean = true,
    val pendingCount: Int = 0,
    val sentSmsCount: Int = 0,
    val sentWaCount: Int = 0,
    val failedCount: Int = 0,
    val recentLogs: List<LogEntry> = emptyList(),
) {
    val isLinked: Boolean
        get() = linkedPhone.isNotBlank() || linkedJid.isNotBlank()
}

@Serializable
data class ActionResponse(
    val ok: Boolean = false,
    val error: String = "",
    val pairingCode: String = "",
    val message: String = "",
)

object PhoneUtils {
    fun normalizeDigits(raw: String): String {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return ""
        val hasPlus = trimmed.startsWith("+")
        val digits = buildString(trimmed.length) {
            for (ch in trimmed) {
                if (ch in '0'..'9') append(ch)
            }
        }
        return if (!hasPlus && digits.startsWith("00") && digits.length > 4) {
            digits.substring(2)
        } else {
            digits
        }
    }

    fun isValidInternationalPhone(raw: String): Boolean {
        val digits = normalizeDigits(raw)
        return digits.length in 7..15
    }

    fun formatE164(raw: String): String {
        val digits = normalizeDigits(raw)
        return if (digits.isEmpty()) "" else "+$digits"
    }
}

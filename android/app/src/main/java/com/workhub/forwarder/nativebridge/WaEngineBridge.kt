package com.workhub.forwarder.nativebridge

import com.workhub.forwarder.data.ActionResponse
import com.workhub.forwarder.data.EngineConfig
import com.workhub.forwarder.data.EngineStateSnapshot
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json

/**
 * JNI bridge to the embedded Go whatsmeow + SQLite forwarding library (libworkhub_wa.so).
 * All strings cross JNI as raw UTF-8 ByteArrays to avoid Android ART Modified-UTF-8 emoji crashes.
 */
object WaEngineBridge {
    private val json = Json {
        ignoreUnknownKeys = true
        encodeDefaults = true
    }

    init {
        System.loadLibrary("workhub_wa")
    }

    private external fun nativeStart(dataDir: ByteArray, configJson: ByteArray): ByteArray
    private external fun nativeStop()
    private external fun nativeUpdateConfig(configJson: ByteArray): ByteArray
    private external fun nativeRequestPairingCode(sourcePhone: ByteArray): ByteArray
    private external fun nativeLogout(): ByteArray
    private external fun nativeEnqueueSms(sender: ByteArray, body: ByteArray, timestampMs: Long): ByteArray
    private external fun nativeSendTestMessage(): ByteArray
    private external fun nativeReconnect()
    private external fun nativeRetryFailed(): ByteArray
    private external fun nativeGetStateJson(): ByteArray
    private external fun nativeWaitNextEventJson(timeoutMs: Long): ByteArray

    fun start(dataDir: String, config: EngineConfig): ActionResponse {
        val cfgBytes = json.encodeToString(config).toByteArray(Charsets.UTF_8)
        val raw = nativeStart(dataDir.toByteArray(Charsets.UTF_8), cfgBytes)
        return decodeAction(raw)
    }

    fun stop() {
        nativeStop()
    }

    fun updateConfig(config: EngineConfig): ActionResponse {
        val cfgBytes = json.encodeToString(config).toByteArray(Charsets.UTF_8)
        return decodeAction(nativeUpdateConfig(cfgBytes))
    }

    fun requestPairingCode(sourcePhone: String): ActionResponse {
        val raw = nativeRequestPairingCode(sourcePhone.toByteArray(Charsets.UTF_8))
        return decodeAction(raw)
    }

    fun logout(): ActionResponse = decodeAction(nativeLogout())

    fun enqueueSms(sender: String, body: String, timestampMs: Long): ActionResponse {
        val raw = nativeEnqueueSms(
            sender.toByteArray(Charsets.UTF_8),
            body.toByteArray(Charsets.UTF_8),
            timestampMs,
        )
        return decodeAction(raw)
    }

    fun sendTestMessage(): ActionResponse = decodeAction(nativeSendTestMessage())

    fun reconnect() {
        nativeReconnect()
    }

    fun retryFailed(): ActionResponse = decodeAction(nativeRetryFailed())

    fun getState(): EngineStateSnapshot = decodeState(nativeGetStateJson())

    fun waitNextEvent(timeoutMs: Long = 15_000L): EngineStateSnapshot? {
        val raw = nativeWaitNextEventJson(timeoutMs)
        if (raw.isEmpty()) return null
        val text = raw.toString(Charsets.UTF_8)
        if (text.isBlank()) return null
        return runCatching { json.decodeFromString<EngineStateSnapshot>(text) }.getOrNull()
    }

    private fun decodeAction(raw: ByteArray): ActionResponse {
        val text = raw.toString(Charsets.UTF_8)
        return runCatching { json.decodeFromString<ActionResponse>(text) }
            .getOrElse { ActionResponse(ok = false, error = "Invalid engine response: $text") }
    }

    private fun decodeState(raw: ByteArray): EngineStateSnapshot {
        val text = raw.toString(Charsets.UTF_8)
        return runCatching { json.decodeFromString<EngineStateSnapshot>(text) }
            .getOrElse { EngineStateSnapshot(status = "error", statusDetail = "Failed to decode state") }
    }
}

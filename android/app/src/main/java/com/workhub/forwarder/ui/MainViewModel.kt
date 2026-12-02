package com.workhub.forwarder.ui

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.workhub.forwarder.data.AppPrefs
import com.workhub.forwarder.data.EngineConfig
import com.workhub.forwarder.data.EngineStateSnapshot
import com.workhub.forwarder.data.PhoneUtils
import com.workhub.forwarder.service.ForwarderService
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

data class MainUiState(
    val engine: EngineStateSnapshot = EngineStateSnapshot(),
    val isServiceRunning: Boolean = false,
    val targetPhoneInput: String = "",
    val sourcePhoneInput: String = "",
    val forwardSms: Boolean = true,
    val forwardWhatsApp: Boolean = true,
    val isRequestingCode: Boolean = false,
    val isSaving: Boolean = false,
    val isUnlinking: Boolean = false,
    val pairingSecondsLeft: Int = 0,
)

class MainViewModel(application: Application) : AndroidViewModel(application) {
    private val prefs = AppPrefs(application)

    private val _uiState = MutableStateFlow(
        MainUiState(
            targetPhoneInput = prefs.targetPhone,
            sourcePhoneInput = prefs.sourcePhone,
            forwardSms = prefs.forwardSms,
            forwardWhatsApp = prefs.forwardWhatsApp,
            isServiceRunning = ForwarderService.isServiceRunning.value,
        ),
    )
    val uiState: StateFlow<MainUiState> = _uiState.asStateFlow()

    private val _messages = MutableSharedFlow<String>(extraBufferCapacity = 8)
    val messages: SharedFlow<String> = _messages.asSharedFlow()

    init {
        if (prefs.serviceEnabled) {
            ForwarderService.start(application)
        }

        viewModelScope.launch {
            ForwarderService.engineState.collect { snap ->
                _uiState.update { it.copy(engine = snap) }
            }
        }

        viewModelScope.launch {
            ForwarderService.isServiceRunning.collect { running ->
                _uiState.update { it.copy(isServiceRunning = running) }
            }
        }

        // Countdown ticker for active WhatsApp pairing codes.
        viewModelScope.launch {
            while (isActive) {
                val expiresAt = _uiState.value.engine.pairingExpiresAt
                val secs = if (expiresAt > 0L) {
                    ((expiresAt - System.currentTimeMillis()) / 1000L).coerceAtLeast(0L).toInt()
                } else {
                    0
                }
                if (_uiState.value.pairingSecondsLeft != secs) {
                    _uiState.update { it.copy(pairingSecondsLeft = secs) }
                }
                delay(1_000L)
            }
        }
    }

    fun onTargetPhoneChanged(value: String) {
        _uiState.update { it.copy(targetPhoneInput = value) }
    }

    fun onSourcePhoneChanged(value: String) {
        _uiState.update { it.copy(sourcePhoneInput = value) }
    }

    fun onForwardSmsToggled(enabled: Boolean) {
        prefs.forwardSms = enabled
        _uiState.update { it.copy(forwardSms = enabled) }
        syncConfigToEngine()
    }

    fun onForwardWhatsAppToggled(enabled: Boolean) {
        prefs.forwardWhatsApp = enabled
        _uiState.update { it.copy(forwardWhatsApp = enabled) }
        syncConfigToEngine()
    }

    fun toggleService(enabled: Boolean) {
        val ctx = getApplication<Application>()
        if (enabled) {
            ForwarderService.start(ctx)
            _messages.tryEmit("Background forwarding started")
        } else {
            ForwarderService.stop(ctx)
            _messages.tryEmit("Background forwarding stopped")
        }
    }

    fun saveTargetSettings() {
        val raw = _uiState.value.targetPhoneInput.trim()
        if (raw.isNotEmpty() && !PhoneUtils.isValidInternationalPhone(raw)) {
            _messages.tryEmit("Enter destination phone with country code (e.g. +15551234567)")
            return
        }
        val formatted = if (raw.isEmpty()) "" else PhoneUtils.formatE164(raw)
        prefs.targetPhone = formatted
        prefs.forwardSms = _uiState.value.forwardSms
        prefs.forwardWhatsApp = _uiState.value.forwardWhatsApp
        _uiState.update { it.copy(targetPhoneInput = formatted, isSaving = true) }

        viewModelScope.launch {
            val ctx = getApplication<Application>()
            if (!ForwarderService.isServiceRunning.value) {
                ForwarderService.start(ctx)
            }
            val resp = ForwarderService.updateConfig(ctx, prefs.toEngineConfig())
            _uiState.update { it.copy(isSaving = false) }
            if (resp.ok) {
                _messages.tryEmit("Forwarding settings saved")
            } else {
                _messages.tryEmit(resp.error.ifBlank { "Failed to update settings" })
            }
        }
    }

    fun requestPairingCode() {
        val raw = _uiState.value.sourcePhoneInput.trim()
        if (!PhoneUtils.isValidInternationalPhone(raw)) {
            _messages.tryEmit("Enter this phone's WhatsApp number with country code (e.g. +15551234567)")
            return
        }
        val formatted = PhoneUtils.formatE164(raw)
        prefs.sourcePhone = formatted
        _uiState.update { it.copy(sourcePhoneInput = formatted, isRequestingCode = true) }

        viewModelScope.launch {
            val ctx = getApplication<Application>()
            if (!ForwarderService.isServiceRunning.value) {
                ForwarderService.start(ctx)
            }
            val resp = ForwarderService.requestPairingCode(ctx, formatted)
            _uiState.update { it.copy(isRequestingCode = false) }
            if (resp.ok && resp.pairingCode.isNotBlank()) {
                _messages.tryEmit("Pairing code ready: ${resp.pairingCode}")
            } else {
                _messages.tryEmit(resp.error.ifBlank { "Could not generate pairing code" })
            }
        }
    }

    fun unlinkWhatsApp() {
        _uiState.update { it.copy(isUnlinking = true) }
        viewModelScope.launch {
            val resp = ForwarderService.logout()
            _uiState.update { it.copy(isUnlinking = false) }
            if (resp.ok) {
                _messages.tryEmit("WhatsApp unlinked")
            } else {
                _messages.tryEmit(resp.error.ifBlank { "Failed to unlink WhatsApp" })
            }
        }
    }

    fun sendTestMessage() {
        val raw = _uiState.value.targetPhoneInput.trim()
        if (!PhoneUtils.isValidInternationalPhone(raw)) {
            _messages.tryEmit("Set a valid destination WhatsApp number first")
            return
        }
        val formatted = PhoneUtils.formatE164(raw)
        prefs.targetPhone = formatted
        _uiState.update { it.copy(targetPhoneInput = formatted) }

        viewModelScope.launch {
            val ctx = getApplication<Application>()
            ForwarderService.updateConfig(ctx, prefs.toEngineConfig())
            val resp = ForwarderService.sendTestMessage(ctx)
            if (resp.ok) {
                _messages.tryEmit("Test message queued to $formatted")
            } else {
                _messages.tryEmit(resp.error.ifBlank { "Failed to queue test message" })
            }
        }
    }

    fun retryFailed() {
        viewModelScope.launch {
            val resp = ForwarderService.retryFailed()
            _messages.tryEmit(
                if (resp.ok) resp.message.ifBlank { "Retrying failed messages" }
                else resp.error.ifBlank { "Retry failed" },
            )
        }
    }

    fun showMessage(message: String) {
        _messages.tryEmit(message)
    }

    private fun syncConfigToEngine() {
        viewModelScope.launch {
            val ctx = getApplication<Application>()
            if (ForwarderService.isServiceRunning.value) {
                ForwarderService.updateConfig(
                    ctx,
                    EngineConfig(
                        targetPhone = prefs.targetPhone,
                        forwardSms = prefs.forwardSms,
                        forwardWhatsApp = prefs.forwardWhatsApp,
                    ),
                )
            }
        }
    }
}

package com.workhub.forwarder.service

import android.app.Notification
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.ConnectivityManager
import android.net.Network
import android.os.Build
import android.os.IBinder
import android.os.PowerManager
import android.util.Log
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import androidx.core.content.ContextCompat
import com.workhub.forwarder.MainActivity
import com.workhub.forwarder.R
import com.workhub.forwarder.WorkHubApp
import com.workhub.forwarder.data.ActionResponse
import com.workhub.forwarder.data.AppPrefs
import com.workhub.forwarder.data.EngineConfig
import com.workhub.forwarder.data.EngineStateSnapshot
import com.workhub.forwarder.nativebridge.WaEngineBridge
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File

class ForwarderService : Service() {
    private val serviceScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private var eventLoopJob: Job? = null
    private var networkCallback: ConnectivityManager.NetworkCallback? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        _isServiceRunning.value = true
        registerNetworkMonitor()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_STOP) {
            stopServiceGracefully()
            return START_NOT_STICKY
        }

        // Must enter foreground immediately to satisfy Android 8+/14+/15+ FGS timing requirements.
        promoteToForeground(_engineState.value)

        val action = intent?.action
        val smsSender = intent?.getStringExtra(EXTRA_SMS_SENDER)
        val smsBody = intent?.getStringExtra(EXTRA_SMS_BODY)
        val smsTimestamp = intent?.getLongExtra(EXTRA_SMS_TIMESTAMP, 0L) ?: 0L

        serviceScope.launch {
            ensureEngineStarted(applicationContext)
            startEventWatcherIfNeeded()

            if (action == ACTION_ENQUEUE_SMS && !smsBody.isNullOrBlank()) {
                val wakeLock = acquireShortWakeLock()
                try {
                    val resp = WaEngineBridge.enqueueSms(
                        sender = smsSender ?: "Unknown",
                        body = smsBody,
                        timestampMs = smsTimestamp,
                    )
                    if (!resp.ok) {
                        Log.w(TAG, "SMS enqueue returned error: ${resp.error}")
                    }
                    refreshStateAndNotification()
                } finally {
                    releaseWakeLock(wakeLock)
                }
            }
        }

        return START_STICKY
    }

    override fun onDestroy() {
        unregisterNetworkMonitor()
        eventLoopJob?.cancel()
        eventLoopJob = null
        serviceScope.cancel()
        _isServiceRunning.value = false
        super.onDestroy()
    }

    private fun stopServiceGracefully() {
        AppPrefs(applicationContext).serviceEnabled = false
        eventLoopJob?.cancel()
        eventLoopJob = null
        serviceScope.launch {
            WaEngineBridge.stop()
            val snap = WaEngineBridge.getState()
            _engineState.value = snap
            withContext(Dispatchers.Main) {
                ServiceCompat.stopForeground(this@ForwarderService, ServiceCompat.STOP_FOREGROUND_REMOVE)
                stopSelf()
            }
        }
    }

    private fun startEventWatcherIfNeeded() {
        if (eventLoopJob?.isActive == true) return
        eventLoopJob = serviceScope.launch {
            refreshStateAndNotification()
            while (isActive) {
                val updated = WaEngineBridge.waitNextEvent(15_000L)
                if (updated != null) {
                    _engineState.value = updated
                    updateNotification(updated)
                }
            }
        }
    }

    private fun refreshStateAndNotification() {
        val snap = WaEngineBridge.getState()
        _engineState.value = snap
        updateNotification(snap)
    }

    private fun promoteToForeground(state: EngineStateSnapshot) {
        val notification = buildNotification(state)
        val fgsType = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            ServiceInfo.FOREGROUND_SERVICE_TYPE_REMOTE_MESSAGING
        } else {
            0
        }
        ServiceCompat.startForeground(this, NOTIFICATION_ID, notification, fgsType)
    }

    private fun updateNotification(state: EngineStateSnapshot) {
        val manager = getSystemService(NotificationManager::class.java) ?: return
        manager.notify(NOTIFICATION_ID, buildNotification(state))
    }

    private fun buildNotification(state: EngineStateSnapshot): Notification {
        val launchIntent = Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        val pendingIntent = PendingIntent.getActivity(
            this,
            0,
            launchIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )

        val title = when (state.status) {
            "connected" -> "WA Auto Forwarder (${state.linkedPhone.ifBlank { "Linked" }})"
            "pairing" -> "WA Auto Forwarder — Enter Pairing Code"
            "connecting" -> "WA Auto Forwarder Connecting…"
            "disconnected" -> "WA Auto Forwarder Reconnecting…"
            "logged_out" -> "WA Auto Forwarder Unlinked"
            "unpaired" -> "WA Auto Forwarder — Link WhatsApp"
            else -> "WA Auto Forwarder"
        }

        val text = when (state.status) {
            "connected" -> {
                val queueNote = if (state.pendingCount > 0) " • ${state.pendingCount} queued" else ""
                "Forwarded ${state.sentSmsCount} SMS, ${state.sentWaCount} WhatsApp$queueNote"
            }
            else -> state.statusDetail.ifBlank { "Running in background" }
        }

        return NotificationCompat.Builder(this, WorkHubApp.NOTIFICATION_CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(title)
            .setContentText(text)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setPriority(NotificationCompat.PRIORITY_LOW)
            .setCategory(NotificationCompat.CATEGORY_SERVICE)
            .setContentIntent(pendingIntent)
            .build()
    }

    private fun registerNetworkMonitor() {
        val cm = getSystemService(ConnectivityManager::class.java) ?: return
        val callback = object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: Network) {
                serviceScope.launch {
                    WaEngineBridge.reconnect()
                }
            }
        }
        runCatching {
            cm.registerDefaultNetworkCallback(callback)
            networkCallback = callback
        }.onFailure {
            Log.w(TAG, "Unable to register default network callback", it)
        }
    }

    private fun unregisterNetworkMonitor() {
        val cb = networkCallback ?: return
        networkCallback = null
        val cm = getSystemService(ConnectivityManager::class.java) ?: return
        runCatching { cm.unregisterNetworkCallback(cb) }
    }

    private fun acquireShortWakeLock(): PowerManager.WakeLock? {
        return runCatching {
            val pm = getSystemService(PowerManager::class.java) ?: return null
            pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "WorkHub:SmsIngest").apply {
                setReferenceCounted(false)
                acquire(5_000L)
            }
        }.getOrNull()
    }

    private fun releaseWakeLock(wakeLock: PowerManager.WakeLock?) {
        runCatching {
            if (wakeLock?.isHeld == true) wakeLock.release()
        }
    }

    companion object {
        private const val TAG = "ForwarderService"
        private const val NOTIFICATION_ID = 4011

        const val ACTION_START = "com.workhub.forwarder.action.START"
        const val ACTION_STOP = "com.workhub.forwarder.action.STOP"
        const val ACTION_ENQUEUE_SMS = "com.workhub.forwarder.action.ENQUEUE_SMS"

        const val EXTRA_SMS_SENDER = "sms_sender"
        const val EXTRA_SMS_BODY = "sms_body"
        const val EXTRA_SMS_TIMESTAMP = "sms_timestamp"

        private val _engineState = MutableStateFlow(EngineStateSnapshot())
        val engineState: StateFlow<EngineStateSnapshot> = _engineState.asStateFlow()

        private val _isServiceRunning = MutableStateFlow(false)
        val isServiceRunning: StateFlow<Boolean> = _isServiceRunning.asStateFlow()

        private val startLock = Any()

        fun start(context: Context) {
            AppPrefs(context).serviceEnabled = true
            val intent = Intent(context, ForwarderService::class.java).apply {
                action = ACTION_START
            }
            ContextCompat.startForegroundService(context, intent)
        }

        fun stop(context: Context) {
            AppPrefs(context).serviceEnabled = false
            val intent = Intent(context, ForwarderService::class.java).apply {
                action = ACTION_STOP
            }
            runCatching { context.startService(intent) }
        }

        fun enqueueSms(context: Context, sender: String, body: String, timestampMs: Long) {
            val intent = Intent(context, ForwarderService::class.java).apply {
                action = ACTION_ENQUEUE_SMS
                putExtra(EXTRA_SMS_SENDER, sender)
                putExtra(EXTRA_SMS_BODY, body)
                putExtra(EXTRA_SMS_TIMESTAMP, timestampMs)
            }
            ContextCompat.startForegroundService(context, intent)
        }

        fun ensureEngineStarted(context: Context): ActionResponse {
            synchronized(startLock) {
                val dataDir = File(context.applicationContext.filesDir, "workhub_engine").absolutePath
                val cfg = AppPrefs(context.applicationContext).toEngineConfig()
                val resp = WaEngineBridge.start(dataDir, cfg)
                _engineState.value = WaEngineBridge.getState()
                return resp
            }
        }

        suspend fun updateConfig(context: Context, config: EngineConfig): ActionResponse =
            withContext(Dispatchers.IO) {
                ensureEngineStarted(context)
                val resp = WaEngineBridge.updateConfig(config)
                _engineState.value = WaEngineBridge.getState()
                resp
            }

        suspend fun requestPairingCode(context: Context, sourcePhone: String): ActionResponse =
            withContext(Dispatchers.IO) {
                ensureEngineStarted(context)
                val resp = WaEngineBridge.requestPairingCode(sourcePhone)
                _engineState.value = WaEngineBridge.getState()
                resp
            }

        suspend fun logout(): ActionResponse = withContext(Dispatchers.IO) {
            val resp = WaEngineBridge.logout()
            _engineState.value = WaEngineBridge.getState()
            resp
        }

        suspend fun sendTestMessage(context: Context): ActionResponse = withContext(Dispatchers.IO) {
            ensureEngineStarted(context)
            val resp = WaEngineBridge.sendTestMessage()
            _engineState.value = WaEngineBridge.getState()
            resp
        }

        suspend fun retryFailed(): ActionResponse = withContext(Dispatchers.IO) {
            val resp = WaEngineBridge.retryFailed()
            _engineState.value = WaEngineBridge.getState()
            resp
        }

        suspend fun refreshState() = withContext(Dispatchers.IO) {
            _engineState.value = WaEngineBridge.getState()
        }
    }
}

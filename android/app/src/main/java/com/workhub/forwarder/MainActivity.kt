package com.workhub.forwarder

import android.Manifest
import android.annotation.SuppressLint
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.PowerManager
import android.provider.Settings
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.activity.viewModels
import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.core.content.ContextCompat
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.workhub.forwarder.ui.MainScreen
import com.workhub.forwarder.ui.MainViewModel
import com.workhub.forwarder.ui.PermissionStatus
import com.workhub.forwarder.ui.WorkHubTheme

class MainActivity : ComponentActivity() {
    private val viewModel: MainViewModel by viewModels()

    private var permissionStatusState by mutableStateOf(
        PermissionStatus(
            hasSmsPermission = false,
            hasNotificationPermission = true,
            isBatteryUnrestricted = false,
        ),
    )

    private val smsPermissionLauncher = registerForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) {
        refreshPermissions()
    }

    private val notificationPermissionLauncher = registerForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) {
        refreshPermissions()
    }

    private val batterySettingsLauncher = registerForActivityResult(
        ActivityResultContracts.StartActivityForResult(),
    ) {
        refreshPermissions()
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        refreshPermissions()

        setContent {
            WorkHubTheme {
                val uiState by viewModel.uiState.collectAsStateWithLifecycle()
                val snackbarHostState = remember { SnackbarHostState() }

                LaunchedEffect(Unit) {
                    viewModel.messages.collect { message ->
                        snackbarHostState.showSnackbar(message)
                    }
                }

                MainScreen(
                    uiState = uiState,
                    permissions = permissionStatusState,
                    snackbarHostState = snackbarHostState,
                    onToggleService = viewModel::toggleService,
                    onRequestSmsPermission = {
                        smsPermissionLauncher.launch(Manifest.permission.RECEIVE_SMS)
                    },
                    onRequestNotificationPermission = {
                        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                            notificationPermissionLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
                        }
                    },
                    onRequestBatteryOptimizationExemption = ::requestIgnoreBatteryOptimizations,
                    onSourcePhoneChanged = viewModel::onSourcePhoneChanged,
                    onRequestPairingCode = viewModel::requestPairingCode,
                    onUnlinkWhatsApp = viewModel::unlinkWhatsApp,
                    onTargetPhoneChanged = viewModel::onTargetPhoneChanged,
                    onForwardSmsToggled = viewModel::onForwardSmsToggled,
                    onForwardWhatsAppToggled = viewModel::onForwardWhatsAppToggled,
                    onSaveTarget = viewModel::saveTargetSettings,
                    onSendTest = viewModel::sendTestMessage,
                    onRetryFailed = viewModel::retryFailed,
                    onShowMessage = viewModel::showMessage,
                )
            }
        }
    }

    override fun onResume() {
        super.onResume()
        refreshPermissions()
    }

    private fun refreshPermissions() {
        val hasSms = ContextCompat.checkSelfPermission(
            this,
            Manifest.permission.RECEIVE_SMS,
        ) == PackageManager.PERMISSION_GRANTED

        val hasNotif = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            ContextCompat.checkSelfPermission(
                this,
                Manifest.permission.POST_NOTIFICATIONS,
            ) == PackageManager.PERMISSION_GRANTED
        } else {
            true
        }

        val pm = getSystemService(PowerManager::class.java)
        val batteryOk = pm?.isIgnoringBatteryOptimizations(packageName) == true

        permissionStatusState = PermissionStatus(
            hasSmsPermission = hasSms,
            hasNotificationPermission = hasNotif,
            isBatteryUnrestricted = batteryOk,
        )
    }

    @SuppressLint("BatteryLife")
    private fun requestIgnoreBatteryOptimizations() {
        val intent = Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS).apply {
            data = Uri.parse("package:$packageName")
        }
        runCatching {
            batterySettingsLauncher.launch(intent)
        }.onFailure {
            val fallback = Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS)
            runCatching { batterySettingsLauncher.launch(fallback) }
        }
    }
}

package com.workhub.forwarder.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.filled.BatteryAlert
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.ErrorOutline
import androidx.compose.material.icons.filled.LinkOff
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Schedule
import androidx.compose.material.icons.filled.Sms
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.workhub.forwarder.data.LogEntry
import com.workhub.forwarder.data.PhoneUtils
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

data class PermissionStatus(
    val hasSmsPermission: Boolean,
    val hasNotificationPermission: Boolean,
    val isBatteryUnrestricted: Boolean,
) {
    val allGranted: Boolean
        get() = hasSmsPermission && hasNotificationPermission && isBatteryUnrestricted
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun MainScreen(
    uiState: MainUiState,
    permissions: PermissionStatus,
    snackbarHostState: SnackbarHostState,
    onToggleService: (Boolean) -> Unit,
    onRequestSmsPermission: () -> Unit,
    onRequestNotificationPermission: () -> Unit,
    onRequestBatteryOptimizationExemption: () -> Unit,
    onSourcePhoneChanged: (String) -> Unit,
    onRequestPairingCode: () -> Unit,
    onUnlinkWhatsApp: () -> Unit,
    onTargetPhoneChanged: (String) -> Unit,
    onForwardSmsToggled: (Boolean) -> Unit,
    onForwardWhatsAppToggled: (Boolean) -> Unit,
    onSaveTarget: () -> Unit,
    onSendTest: () -> Unit,
    onRetryFailed: () -> Unit,
    onShowMessage: (String) -> Unit,
) {
    var showUnlinkDialog by remember { mutableStateOf(false) }

    if (showUnlinkDialog) {
        AlertDialog(
            onDismissRequest = { showUnlinkDialog = false },
            title = { Text("Unlink WhatsApp?") },
            text = {
                Text("This disconnects WA Auto Forwarder from WhatsApp Linked Devices and stops forwarding until you pair again.")
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        showUnlinkDialog = false
                        onUnlinkWhatsApp()
                    },
                ) {
                    Text("Unlink", color = MaterialTheme.colorScheme.error)
                }
            },
            dismissButton = {
                TextButton(onClick = { showUnlinkDialog = false }) {
                    Text("Cancel")
                }
            },
        )
    }

    Scaffold(
        topBar = {
            TopAppBar(
                title = {
                    Column {
                        Text(
                            text = "WhatsApp Auto Forwarder",
                            style = MaterialTheme.typography.titleLarge,
                            fontWeight = FontWeight.SemiBold,
                        )
                        Text(
                            text = "Local SMS & WhatsApp relay (no server)",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                },
                colors = TopAppBarDefaults.topAppBarColors(
                    containerColor = MaterialTheme.colorScheme.background,
                ),
            )
        },
        snackbarHost = { SnackbarHost(snackbarHostState) },
        containerColor = MaterialTheme.colorScheme.background,
    ) { innerPadding ->
        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding),
            contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            item {
                StatusOverviewCard(
                    uiState = uiState,
                    onToggleService = onToggleService,
                    onRetryFailed = onRetryFailed,
                )
            }

            item {
                PermissionsCard(
                    permissions = permissions,
                    onRequestSms = onRequestSmsPermission,
                    onRequestNotifications = onRequestNotificationPermission,
                    onRequestBattery = onRequestBatteryOptimizationExemption,
                )
            }

            item {
                WhatsAppLinkCard(
                    uiState = uiState,
                    onSourcePhoneChanged = onSourcePhoneChanged,
                    onRequestPairingCode = onRequestPairingCode,
                    onConfirmUnlink = { showUnlinkDialog = true },
                    onShowMessage = onShowMessage,
                )
            }

            item {
                ForwardingSettingsCard(
                    uiState = uiState,
                    onTargetPhoneChanged = onTargetPhoneChanged,
                    onForwardSmsToggled = onForwardSmsToggled,
                    onForwardWhatsAppToggled = onForwardWhatsAppToggled,
                    onSaveTarget = onSaveTarget,
                    onSendTest = onSendTest,
                )
            }

            item {
                Text(
                    text = "Recent Activity",
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.SemiBold,
                    modifier = Modifier.padding(top = 4.dp, bottom = 2.dp),
                )
            }

            if (uiState.engine.recentLogs.isEmpty()) {
                item {
                    Card(
                        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
                        shape = RoundedCornerShape(16.dp),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text(
                            text = "No forwarded messages yet. Link WhatsApp and send a test message to verify everything works.",
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.padding(16.dp),
                        )
                    }
                }
            } else {
                items(uiState.engine.recentLogs, key = { it.id }) { entry ->
                    ActivityLogRow(entry = entry)
                }
            }

            item {
                Spacer(modifier = Modifier.height(16.dp))
            }
        }
    }
}

@Composable
private fun StatusOverviewCard(
    uiState: MainUiState,
    onToggleService: (Boolean) -> Unit,
    onRetryFailed: () -> Unit,
) {
    val engine = uiState.engine
    val (statusLabel, statusColor) = when (engine.status) {
        "connected" -> "Connected" to StatusColors.Connected
        "pairing" -> "Enter Pairing Code" to StatusColors.Warning
        "connecting" -> "Connecting…" to StatusColors.Warning
        "disconnected" -> "Reconnecting…" to StatusColors.Warning
        "logged_out" -> "Unlinked" to StatusColors.Error
        "error" -> "Attention Needed" to StatusColors.Error
        "unpaired" -> "Ready to Pair" to StatusColors.Neutral
        else -> "Stopped" to StatusColors.Neutral
    }

    Card(
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
        shape = RoundedCornerShape(18.dp),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(modifier = Modifier.padding(16.dp)) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    modifier = Modifier.weight(1f),
                ) {
                    Box(
                        modifier = Modifier
                            .size(11.dp)
                            .clip(CircleShape)
                            .background(statusColor),
                    )
                    Spacer(modifier = Modifier.width(10.dp))
                    Column {
                        Text(
                            text = statusLabel,
                            style = MaterialTheme.typography.titleMedium,
                            fontWeight = FontWeight.SemiBold,
                        )
                        Text(
                            text = engine.statusDetail.ifBlank { "Background service idle" },
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
                Spacer(modifier = Modifier.width(8.dp))
                Switch(
                    checked = uiState.isServiceRunning,
                    onCheckedChange = onToggleService,
                )
            }

            Spacer(modifier = Modifier.height(14.dp))

            Row(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                modifier = Modifier.fillMaxWidth(),
            ) {
                StatChip(
                    label = "SMS Sent",
                    value = engine.sentSmsCount.toString(),
                    modifier = Modifier.weight(1f),
                )
                StatChip(
                    label = "WA Sent",
                    value = engine.sentWaCount.toString(),
                    modifier = Modifier.weight(1f),
                )
                StatChip(
                    label = "Queued",
                    value = engine.pendingCount.toString(),
                    modifier = Modifier.weight(1f),
                )
            }

            if (engine.failedCount > 0) {
                Spacer(modifier = Modifier.height(10.dp))
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(MaterialTheme.colorScheme.errorContainer)
                        .padding(horizontal = 12.dp, vertical = 8.dp),
                ) {
                    Text(
                        text = "${engine.failedCount} message(s) failed delivery",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onErrorContainer,
                        fontWeight = FontWeight.Medium,
                    )
                    TextButton(onClick = onRetryFailed) {
                        Icon(
                            imageVector = Icons.Default.Refresh,
                            contentDescription = null,
                            modifier = Modifier.size(16.dp),
                        )
                        Spacer(modifier = Modifier.width(4.dp))
                        Text("Retry")
                    }
                }
            }
        }
    }
}

@Composable
private fun StatChip(label: String, value: String, modifier: Modifier = Modifier) {
    Column(
        horizontalAlignment = Alignment.CenterHorizontally,
        modifier = modifier
            .clip(RoundedCornerShape(12.dp))
            .background(MaterialTheme.colorScheme.surfaceVariant)
            .padding(vertical = 10.dp, horizontal = 8.dp),
    ) {
        Text(
            text = value,
            style = MaterialTheme.typography.titleMedium,
            fontWeight = FontWeight.Bold,
        )
        Text(
            text = label,
            style = MaterialTheme.typography.labelSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
private fun PermissionsCard(
    permissions: PermissionStatus,
    onRequestSms: () -> Unit,
    onRequestNotifications: () -> Unit,
    onRequestBattery: () -> Unit,
) {
    Card(
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
        shape = RoundedCornerShape(18.dp),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(modifier = Modifier.padding(16.dp)) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
                modifier = Modifier.fillMaxWidth(),
            ) {
                Text(
                    text = "Background Permissions",
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.SemiBold,
                )
                if (permissions.allGranted) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Icon(
                            imageVector = Icons.Default.CheckCircle,
                            contentDescription = null,
                            tint = StatusColors.Connected,
                            modifier = Modifier.size(18.dp),
                        )
                        Spacer(modifier = Modifier.width(4.dp))
                        Text(
                            text = "Ready",
                            style = MaterialTheme.typography.labelMedium,
                            color = StatusColors.Connected,
                            fontWeight = FontWeight.SemiBold,
                        )
                    }
                }
            }

            if (!permissions.allGranted) {
                Spacer(modifier = Modifier.height(10.dp))
                PermissionRow(
                    icon = Icons.Default.Sms,
                    title = "Receive SMS",
                    subtitle = "Required to capture incoming text messages",
                    granted = permissions.hasSmsPermission,
                    actionLabel = "Allow",
                    onAction = onRequestSms,
                )
                HorizontalDivider(modifier = Modifier.padding(vertical = 8.dp))
                PermissionRow(
                    icon = Icons.Default.Notifications,
                    title = "Notifications",
                    subtitle = "Shows persistent background status indicator",
                    granted = permissions.hasNotificationPermission,
                    actionLabel = "Allow",
                    onAction = onRequestNotifications,
                )
                HorizontalDivider(modifier = Modifier.padding(vertical = 8.dp))
                PermissionRow(
                    icon = Icons.Default.BatteryAlert,
                    title = "Unrestricted Battery",
                    subtitle = "Prevents Android from sleeping the background service",
                    granted = permissions.isBatteryUnrestricted,
                    actionLabel = "Fix",
                    onAction = onRequestBattery,
                )
            }
        }
    }
}

@Composable
private fun PermissionRow(
    icon: ImageVector,
    title: String,
    subtitle: String,
    granted: Boolean,
    actionLabel: String,
    onAction: () -> Unit,
) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = if (granted) StatusColors.Connected else MaterialTheme.colorScheme.primary,
            modifier = Modifier.size(22.dp),
        )
        Spacer(modifier = Modifier.width(12.dp))
        Column(modifier = Modifier.weight(1f)) {
            Text(text = title, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Medium)
            Text(
                text = subtitle,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        Spacer(modifier = Modifier.width(8.dp))
        if (granted) {
            Icon(
                imageVector = Icons.Default.CheckCircle,
                contentDescription = "Granted",
                tint = StatusColors.Connected,
                modifier = Modifier.size(20.dp),
            )
        } else {
            FilledTonalButton(
                onClick = onAction,
                contentPadding = PaddingValues(horizontal = 14.dp, vertical = 6.dp),
            ) {
                Text(actionLabel)
            }
        }
    }
}

@Composable
private fun WhatsAppLinkCard(
    uiState: MainUiState,
    onSourcePhoneChanged: (String) -> Unit,
    onRequestPairingCode: () -> Unit,
    onConfirmUnlink: () -> Unit,
    onShowMessage: (String) -> Unit,
) {
    val engine = uiState.engine
    val clipboard = LocalClipboardManager.current

    Card(
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
        shape = RoundedCornerShape(18.dp),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(modifier = Modifier.padding(16.dp)) {
            Text(
                text = "1. Link This Phone's WhatsApp",
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.SemiBold,
            )
            Spacer(modifier = Modifier.height(4.dp))

            if (engine.isLinked) {
                Text(
                    text = "Linked via WhatsApp Linked Devices as ${engine.linkedPhone.ifBlank { engine.linkedJid }}",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Spacer(modifier = Modifier.height(12.dp))
                OutlinedButton(
                    onClick = onConfirmUnlink,
                    enabled = !uiState.isUnlinking,
                ) {
                    Icon(
                        imageVector = Icons.Default.LinkOff,
                        contentDescription = null,
                        modifier = Modifier.size(18.dp),
                    )
                    Spacer(modifier = Modifier.width(6.dp))
                    Text(if (uiState.isUnlinking) "Unlinking…" else "Unlink WhatsApp")
                }
            } else {
                Text(
                    text = "Enter the WhatsApp number on THIS phone (with country code) to link without scanning a QR code.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Spacer(modifier = Modifier.height(12.dp))

                OutlinedTextField(
                    value = uiState.sourcePhoneInput,
                    onValueChange = onSourcePhoneChanged,
                    label = { Text("This phone's WhatsApp number") },
                    placeholder = { Text("+15551234567") },
                    singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Phone),
                    modifier = Modifier.fillMaxWidth(),
                )
                Spacer(modifier = Modifier.height(10.dp))

                Button(
                    onClick = onRequestPairingCode,
                    enabled = !uiState.isRequestingCode,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    if (uiState.isRequestingCode) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(18.dp),
                            strokeWidth = 2.dp,
                            color = MaterialTheme.colorScheme.onPrimary,
                        )
                        Spacer(modifier = Modifier.width(8.dp))
                        Text("Requesting pairing code…")
                    } else {
                        Text(
                            if (engine.pairingCode.isNotBlank()) "Generate New Pairing Code"
                            else "Get 8-Digit Pairing Code",
                        )
                    }
                }

                if (engine.pairingCode.isNotBlank()) {
                    Spacer(modifier = Modifier.height(14.dp))
                    Column(
                        horizontalAlignment = Alignment.CenterHorizontally,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(14.dp))
                            .background(MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.55f))
                            .border(
                                width = 1.dp,
                                color = MaterialTheme.colorScheme.primary.copy(alpha = 0.4f),
                                shape = RoundedCornerShape(14.dp),
                            )
                            .padding(14.dp),
                    ) {
                        Text(
                            text = engine.pairingCode,
                            fontFamily = FontFamily.Monospace,
                            fontSize = 28.sp,
                            fontWeight = FontWeight.Bold,
                            letterSpacing = 3.sp,
                            color = MaterialTheme.colorScheme.onPrimaryContainer,
                        )
                        if (uiState.pairingSecondsLeft > 0) {
                            val mins = uiState.pairingSecondsLeft / 60
                            val secs = uiState.pairingSecondsLeft % 60
                            Text(
                                text = String.format(Locale.US, "Expires in %d:%02d", mins, secs),
                                style = MaterialTheme.typography.labelMedium,
                                color = MaterialTheme.colorScheme.onPrimaryContainer.copy(alpha = 0.8f),
                            )
                        }
                        Spacer(modifier = Modifier.height(10.dp))
                        FilledTonalButton(
                            onClick = {
                                val rawDigits = engine.pairingCode.replace("-", "")
                                clipboard.setText(AnnotatedString(rawDigits))
                                onShowMessage("Copied pairing code ${engine.pairingCode}")
                            },
                        ) {
                            Icon(
                                imageVector = Icons.Default.ContentCopy,
                                contentDescription = null,
                                modifier = Modifier.size(16.dp),
                            )
                            Spacer(modifier = Modifier.width(6.dp))
                            Text("Copy Code")
                        }
                        Spacer(modifier = Modifier.height(8.dp))
                        Text(
                            text = "Open WhatsApp → Linked devices → Link a device → Link with phone number instead, then paste this code.",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onPrimaryContainer,
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun ForwardingSettingsCard(
    uiState: MainUiState,
    onTargetPhoneChanged: (String) -> Unit,
    onForwardSmsToggled: (Boolean) -> Unit,
    onForwardWhatsAppToggled: (Boolean) -> Unit,
    onSaveTarget: () -> Unit,
    onSendTest: () -> Unit,
) {
    val validTarget = PhoneUtils.isValidInternationalPhone(uiState.targetPhoneInput)

    Card(
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
        shape = RoundedCornerShape(18.dp),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(modifier = Modifier.padding(16.dp)) {
            Text(
                text = "2. Forward Destination & Rules",
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.SemiBold,
            )
            Spacer(modifier = Modifier.height(4.dp))
            Text(
                text = "All incoming SMS and direct WhatsApp text messages will be sent to this other WhatsApp number.",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Spacer(modifier = Modifier.height(12.dp))

            OutlinedTextField(
                value = uiState.targetPhoneInput,
                onValueChange = onTargetPhoneChanged,
                label = { Text("Destination WhatsApp number") },
                placeholder = { Text("+15559876543") },
                supportingText = { Text("Include country code (e.g. +1, +44, +966)") },
                singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Phone),
                modifier = Modifier.fillMaxWidth(),
            )

            Spacer(modifier = Modifier.height(12.dp))

            RuleToggleRow(
                title = "Forward all SMS → WhatsApp",
                subtitle = "Forwards every incoming text message, including long multi-part SMS",
                checked = uiState.forwardSms,
                onCheckedChange = onForwardSmsToggled,
            )
            HorizontalDivider(modifier = Modifier.padding(vertical = 8.dp))
            RuleToggleRow(
                title = "Forward WhatsApp DMs → WhatsApp",
                subtitle = "Direct 1-to-1 text chats only; groups, channels, media, and loops are skipped",
                checked = uiState.forwardWhatsApp,
                onCheckedChange = onForwardWhatsAppToggled,
            )

            Spacer(modifier = Modifier.height(14.dp))

            Row(
                horizontalArrangement = Arrangement.spacedBy(10.dp),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Button(
                    onClick = onSaveTarget,
                    enabled = !uiState.isSaving,
                    modifier = Modifier.weight(1f),
                ) {
                    Text(if (uiState.isSaving) "Saving…" else "Save Settings")
                }
                OutlinedButton(
                    onClick = onSendTest,
                    enabled = uiState.engine.isLinked && validTarget,
                    modifier = Modifier.weight(1f),
                ) {
                    Icon(
                        imageVector = Icons.AutoMirrored.Filled.Send,
                        contentDescription = null,
                        modifier = Modifier.size(16.dp),
                    )
                    Spacer(modifier = Modifier.width(6.dp))
                    Text("Send Test")
                }
            }
        }
    }
}

@Composable
private fun RuleToggleRow(
    title: String,
    subtitle: String,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        modifier = Modifier.fillMaxWidth(),
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(text = title, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Medium)
            Text(
                text = subtitle,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        Spacer(modifier = Modifier.width(12.dp))
        Switch(checked = checked, onCheckedChange = onCheckedChange)
    }
}

@Composable
private fun ActivityLogRow(entry: LogEntry) {
    val badgeColor = when (entry.source) {
        "sms" -> StatusColors.SmsBadge
        "whatsapp" -> StatusColors.WhatsAppBadge
        else -> MaterialTheme.colorScheme.primary
    }
    val badgeLabel = when (entry.source) {
        "sms" -> "SMS"
        "whatsapp" -> "WA"
        else -> "TEST"
    }

    val (statusIcon, statusTint) = when (entry.status) {
        "sent" -> Icons.Default.CheckCircle to StatusColors.Connected
        "failed" -> Icons.Default.ErrorOutline to StatusColors.Error
        else -> Icons.Default.Schedule to StatusColors.Warning
    }

    val timeStr = remember(entry.createdAtMs) {
        if (entry.createdAtMs > 0L) {
            SimpleDateFormat("HH:mm:ss", Locale.getDefault()).format(Date(entry.createdAtMs))
        } else {
            ""
        }
    }

    Card(
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
        shape = RoundedCornerShape(14.dp),
        modifier = Modifier.fillMaxWidth(),
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 14.dp, vertical = 12.dp),
        ) {
            Surface(
                color = badgeColor.copy(alpha = 0.14f),
                shape = RoundedCornerShape(8.dp),
            ) {
                Text(
                    text = badgeLabel,
                    color = badgeColor,
                    style = MaterialTheme.typography.labelSmall,
                    fontWeight = FontWeight.Bold,
                    modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                )
            }

            Spacer(modifier = Modifier.width(10.dp))

            Column(modifier = Modifier.weight(1f)) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        text = entry.sender,
                        style = MaterialTheme.typography.bodyMedium,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f),
                    )
                    if (timeStr.isNotEmpty()) {
                        Spacer(modifier = Modifier.width(8.dp))
                        Text(
                            text = timeStr,
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
                Text(
                    text = entry.preview,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                if (entry.lastError.isNotBlank() && entry.status != "sent") {
                    Text(
                        text = entry.lastError,
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.error,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }

            Spacer(modifier = Modifier.width(10.dp))

            Icon(
                imageVector = statusIcon,
                contentDescription = entry.status,
                tint = statusTint,
                modifier = Modifier.size(20.dp),
            )
        }
    }
}

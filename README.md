<img src="assets/icon.svg" width="64" height="64" alt="">

# WorkHub Forwarder

Self-contained Android background app that forwards messages from a source Android phone to another WhatsApp number — with **no external server required**:

1. **All incoming SMS messages** (including long multi-part SMS) → forwarded to your destination WhatsApp number.
2. **All incoming direct WhatsApp text messages** on this phone's WhatsApp account → forwarded to your destination WhatsApp number.

> **Minimal one-way scope:** Groups, channels/newsletters, status broadcasts, media (photos, videos, audio, stickers, documents), history-sync backlogs, outgoing messages, and messages from the destination phone (loop prevention) are automatically skipped.

## Features

- **100% on-device**: Embedded Go (`whatsmeow`) WhatsApp Linked Device engine compiled natively into the Android APK (`libworkhub_wa.so`).
- **8-digit phone-number pairing**: Link WhatsApp directly on the same phone without needing a second screen to scan a QR code.
- **Reliable background delivery**:
  - Persistent Android Foreground Service (`remoteMessaging` type, compatible with Android 14/15/16/17).
  - Auto-starts on reboot (`BOOT_COMPLETED`) and app update (`MY_PACKAGE_REPLACED`).
  - Automatic reconnect on Wi-Fi / cellular network handoffs.
  - Durable local SQLite outbox (`workhub_bridge.db`) with deduplication and exponential backoff retry when offline.
- **16KB page-size aligned**: Native JNI libraries (`arm64-v8a`, `armeabi-v7a`, `x86_64`) are built with `-Wl,-z,max-page-size=16384`.
- **Clean Material 3 UI**: Live connection & delivery counters, permission checklist, pairing code copy + countdown, toggleable SMS/WhatsApp rules, test message ping, and recent activity log.

## Project Structure

```text
work-hub/
├── engine/                       # Go whatsmeow Linked Device engine, SQLite outbox & JNI bridge
│   ├── cmd/jni/                  # c-shared entrypoints & UTF-8-safe C JNI bridge
│   └── internal/bridge/          # Filtering, loop prevention, outbox store, engine lifecycle & tests
├── android/                      # Kotlin + Jetpack Compose Android app
│   └── app/src/main/java/com/workhub/forwarder/
│       ├── nativebridge/         # JNI wrapper (WaEngineBridge)
│       ├── service/              # Persistent Foreground Service (ForwarderService)
│       ├── receiver/             # SmsReceiver & BootReceiver
│       ├── data/                 # AppPrefs, models & multi-part SmsAggregator
│       └── ui/                   # Jetpack Compose Material 3 screens & ViewModel
└── scripts/
    └── build-native.sh           # Cross-compiles libworkhub_wa.so for Android ABIs via NDK
```

## First-Time Setup on Phone

1. Open **WorkHub Forwarder** on the source Android phone.
2. Under **Background Permissions**, grant:
   - **Receive SMS** — required to capture incoming text messages.
   - **Notifications** — shows the persistent background service status.
   - **Unrestricted Battery** — prevents Android Doze / OEM killers from pausing background forwarding.
3. Under **1. Link This Phone's WhatsApp**:
   - Enter this phone's WhatsApp number with country code (e.g. `+15551234567`).
   - Tap **Get 8-Digit Pairing Code**, tap **Copy Code**, then open **WhatsApp → Linked devices → Link a device → Link with phone number instead** and paste the code.
4. Under **2. Forward Destination & Rules**:
   - Enter your other phone's WhatsApp number with country code and tap **Save Settings**.
   - Tap **Send Test** to verify end-to-end delivery.

## Prerequisites (Building from Source)

- **Go** 1.24+
- **Android SDK** (API 35) & **Android NDK** (r27 or r28)
- **JDK** 17 or 21
- **ADB** (optional, for installing onto a connected device)

## Build & Test

```bash
# 1. Run Go engine unit tests with race detector
cd engine && go test -v -race ./...

# 2. Cross-compile libworkhub_wa.so into android/app/src/main/jniLibs/
./scripts/build-native.sh

# 3. Run Android unit tests and build the debug APK
cd android && ./gradlew testDebugUnitTest assembleDebug

# 4. Install onto a connected Android device
adb install -r android/app/build/outputs/apk/debug/app-debug.apk
```

## Notes & Privacy

- All session keys (`whatsmeow.db`) and forwarding history (`workhub_bridge.db`) stay strictly in Android's private app storage (`filesDir/workhub_engine`) with `android:allowBackup="false"`.
- WhatsApp Linked Devices sessions use the unofficial multi-device protocol via [`whatsmeow`](https://github.com/tulir/whatsmeow). Use responsibly for personal forwarding.

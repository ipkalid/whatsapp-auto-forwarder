# Keep JNI native bridge methods intact for libworkhub_wa.so
-keep class com.workhub.forwarder.nativebridge.WaEngineBridge {
    native <methods>;
}
-keep class com.workhub.forwarder.data.** { *; }

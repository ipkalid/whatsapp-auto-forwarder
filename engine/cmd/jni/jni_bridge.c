//go:build android

#include <jni.h>
#include <stdlib.h>
#include <string.h>
#include "_cgo_export.h"

static jbyteArray cstring_to_jbytearray(JNIEnv *env, char *str) {
    if (str == NULL) {
        jbyteArray empty = (*env)->NewByteArray(env, 0);
        return empty;
    }
    jsize len = (jsize)strlen(str);
    jbyteArray arr = (*env)->NewByteArray(env, len);
    if (arr != NULL && len > 0) {
        (*env)->SetByteArrayRegion(env, arr, 0, len, (const jbyte *)str);
    }
    GoFreeCString(str);
    return arr;
}

JNIEXPORT jbyteArray JNICALL
Java_com_workhub_forwarder_nativebridge_WaEngineBridge_nativeStart(
    JNIEnv *env, jobject thiz, jbyteArray dataDirArr, jbyteArray configJsonArr
) {
    (void)thiz;
    jsize dirLen = dataDirArr ? (*env)->GetArrayLength(env, dataDirArr) : 0;
    jbyte *dirBytes = dataDirArr ? (*env)->GetByteArrayElements(env, dataDirArr, NULL) : NULL;

    jsize cfgLen = configJsonArr ? (*env)->GetArrayLength(env, configJsonArr) : 0;
    jbyte *cfgBytes = configJsonArr ? (*env)->GetByteArrayElements(env, configJsonArr, NULL) : NULL;

    char *res = GoStartEngine((char *)dirBytes, (int)dirLen, (char *)cfgBytes, (int)cfgLen);

    if (dirBytes) {
        (*env)->ReleaseByteArrayElements(env, dataDirArr, dirBytes, JNI_ABORT);
    }
    if (cfgBytes) {
        (*env)->ReleaseByteArrayElements(env, configJsonArr, cfgBytes, JNI_ABORT);
    }
    return cstring_to_jbytearray(env, res);
}

JNIEXPORT void JNICALL
Java_com_workhub_forwarder_nativebridge_WaEngineBridge_nativeStop(JNIEnv *env, jobject thiz) {
    (void)env;
    (void)thiz;
    GoStopEngine();
}

JNIEXPORT jbyteArray JNICALL
Java_com_workhub_forwarder_nativebridge_WaEngineBridge_nativeUpdateConfig(
    JNIEnv *env, jobject thiz, jbyteArray configJsonArr
) {
    (void)thiz;
    jsize cfgLen = configJsonArr ? (*env)->GetArrayLength(env, configJsonArr) : 0;
    jbyte *cfgBytes = configJsonArr ? (*env)->GetByteArrayElements(env, configJsonArr, NULL) : NULL;

    char *res = GoUpdateConfig((char *)cfgBytes, (int)cfgLen);

    if (cfgBytes) {
        (*env)->ReleaseByteArrayElements(env, configJsonArr, cfgBytes, JNI_ABORT);
    }
    return cstring_to_jbytearray(env, res);
}

JNIEXPORT jbyteArray JNICALL
Java_com_workhub_forwarder_nativebridge_WaEngineBridge_nativeRequestPairingCode(
    JNIEnv *env, jobject thiz, jbyteArray sourcePhoneArr
) {
    (void)thiz;
    jsize phoneLen = sourcePhoneArr ? (*env)->GetArrayLength(env, sourcePhoneArr) : 0;
    jbyte *phoneBytes = sourcePhoneArr ? (*env)->GetByteArrayElements(env, sourcePhoneArr, NULL) : NULL;

    char *res = GoRequestPairingCode((char *)phoneBytes, (int)phoneLen);

    if (phoneBytes) {
        (*env)->ReleaseByteArrayElements(env, sourcePhoneArr, phoneBytes, JNI_ABORT);
    }
    return cstring_to_jbytearray(env, res);
}

JNIEXPORT jbyteArray JNICALL
Java_com_workhub_forwarder_nativebridge_WaEngineBridge_nativeLogout(JNIEnv *env, jobject thiz) {
    (void)thiz;
    return cstring_to_jbytearray(env, GoLogout());
}

JNIEXPORT jbyteArray JNICALL
Java_com_workhub_forwarder_nativebridge_WaEngineBridge_nativeEnqueueSms(
    JNIEnv *env, jobject thiz, jbyteArray senderArr, jbyteArray bodyArr, jlong timestampMs
) {
    (void)thiz;
    jsize senderLen = senderArr ? (*env)->GetArrayLength(env, senderArr) : 0;
    jbyte *senderBytes = senderArr ? (*env)->GetByteArrayElements(env, senderArr, NULL) : NULL;

    jsize bodyLen = bodyArr ? (*env)->GetArrayLength(env, bodyArr) : 0;
    jbyte *bodyBytes = bodyArr ? (*env)->GetByteArrayElements(env, bodyArr, NULL) : NULL;

    char *res = GoEnqueueSMS((char *)senderBytes, (int)senderLen, (char *)bodyBytes, (int)bodyLen, (long long)timestampMs);

    if (senderBytes) {
        (*env)->ReleaseByteArrayElements(env, senderArr, senderBytes, JNI_ABORT);
    }
    if (bodyBytes) {
        (*env)->ReleaseByteArrayElements(env, bodyArr, bodyBytes, JNI_ABORT);
    }
    return cstring_to_jbytearray(env, res);
}

JNIEXPORT jbyteArray JNICALL
Java_com_workhub_forwarder_nativebridge_WaEngineBridge_nativeSendTestMessage(JNIEnv *env, jobject thiz) {
    (void)thiz;
    return cstring_to_jbytearray(env, GoSendTestMessage());
}

JNIEXPORT void JNICALL
Java_com_workhub_forwarder_nativebridge_WaEngineBridge_nativeReconnect(JNIEnv *env, jobject thiz) {
    (void)env;
    (void)thiz;
    GoReconnect();
}

JNIEXPORT jbyteArray JNICALL
Java_com_workhub_forwarder_nativebridge_WaEngineBridge_nativeRetryFailed(JNIEnv *env, jobject thiz) {
    (void)thiz;
    return cstring_to_jbytearray(env, GoRetryFailed());
}

JNIEXPORT jbyteArray JNICALL
Java_com_workhub_forwarder_nativebridge_WaEngineBridge_nativeGetStateJson(JNIEnv *env, jobject thiz) {
    (void)thiz;
    return cstring_to_jbytearray(env, GoGetStateJSON());
}

JNIEXPORT jbyteArray JNICALL
Java_com_workhub_forwarder_nativebridge_WaEngineBridge_nativeWaitNextEventJson(
    JNIEnv *env, jobject thiz, jlong timeoutMs
) {
    (void)thiz;
    return cstring_to_jbytearray(env, GoWaitNextEventJSON((long long)timeoutMs));
}

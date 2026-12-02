#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ENGINE_DIR="$ROOT_DIR/engine"
JNI_OUT_DIR="$ROOT_DIR/android/app/src/main/jniLibs"

# Locate Android NDK automatically if ANDROID_NDK_HOME is not set.
if [[ -z "${ANDROID_NDK_HOME:-}" ]]; then
  SDK_DIR="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-$HOME/Android/Sdk}}"
  if [[ -d "$SDK_DIR/ndk" ]]; then
    ANDROID_NDK_HOME="$(ls -1d "$SDK_DIR/ndk"/* 2>/dev/null | sort -V | tail -n 1)"
  fi
fi

if [[ -z "${ANDROID_NDK_HOME:-}" || ! -d "$ANDROID_NDK_HOME" ]]; then
  echo "ERROR: Android NDK not found. Set ANDROID_NDK_HOME or install NDK in \$ANDROID_HOME/ndk." >&2
  exit 1
fi

TOOLCHAIN="$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/linux-x86_64/bin"
if [[ ! -d "$TOOLCHAIN" ]]; then
  TOOLCHAIN="$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/darwin-x86_64/bin"
fi
if [[ ! -d "$TOOLCHAIN" ]]; then
  echo "ERROR: Could not locate NDK LLVM prebuilt toolchain in $ANDROID_NDK_HOME" >&2
  exit 1
fi

API_LEVEL="${ANDROID_MIN_SDK:-26}"
echo "Using Android NDK: $ANDROID_NDK_HOME (API $API_LEVEL)"

build_abi() {
  local abi="$1"
  local goarch="$2"
  local goarm="$3"
  local cc="$4"

  echo "==> Building libworkhub_wa.so for $abi ($goarch)..."
  mkdir -p "$JNI_OUT_DIR/$abi"

  local env_args=(
    "CGO_ENABLED=1"
    "GOOS=android"
    "GOARCH=$goarch"
    "CC=$TOOLCHAIN/$cc"
    "CGO_CFLAGS=-O2 -DSQLITE_THREADSAFE=1"
    "CGO_LDFLAGS=-Wl,-z,max-page-size=16384 -lm -llog"
  )
  if [[ -n "$goarm" ]]; then
    env_args+=("GOARM=$goarm")
  fi

  (
    cd "$ENGINE_DIR"
    env "${env_args[@]}" go build \
      -buildmode=c-shared \
      -trimpath \
      -ldflags="-s -w" \
      -o "$JNI_OUT_DIR/$abi/libworkhub_wa.so" \
      ./cmd/jni
  )
  # Remove generated .h beside .so so Gradle doesn't package headers into jniLibs.
  rm -f "$JNI_OUT_DIR/$abi/libworkhub_wa.h"
  ls -lh "$JNI_OUT_DIR/$abi/libworkhub_wa.so"
}

build_abi "arm64-v8a"   "arm64" ""  "aarch64-linux-android${API_LEVEL}-clang"
build_abi "armeabi-v7a" "arm"   "7" "armv7a-linux-androideabi${API_LEVEL}-clang"
build_abi "x86_64"      "amd64" ""  "x86_64-linux-android${API_LEVEL}-clang"

echo "All native Android JNI libraries built successfully!"

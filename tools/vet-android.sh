#!/bin/bash
# go vet of the Go core as Android builds it, with the NDK's compiler for its cgo: the Mac's own
# vet never type-checks the _android.go files, nor sees a test that reads a darwin-only name
# (signingLeafSHA1 in main_test.go broke it on main, 2026-12-02). Go build tags as $1.
# Exit 2, with what to do, when there's no NDK.
set -u
cd "$(dirname "$0")/.."
sdk=${ANDROID_HOME:-$HOME/Library/Android/sdk}
ndk=${ANDROID_NDK:-$(ls -d "$sdk"/ndk/* 2>/dev/null | sort -V | tail -1)}
host=$(uname -s | tr '[:upper:]' '[:lower:]')-x86_64
cc="$ndk/toolchains/llvm/prebuilt/$host/bin/aarch64-linux-android29-clang"
if [ -z "$ndk" ] || [ ! -x "$cc" ]; then
    echo "no Android NDK in $sdk/ndk (or ANDROID_NDK): install one with Android Studio's SDK Manager, or sdkmanager \"ndk;<version>\""
    exit 2
fi
if CC="$cc" GOOS=android GOARCH=arm64 CGO_ENABLED=1 go -C core vet -tags "${1:-sqlite_fts5}" ./...; then
    echo "ok   go vet is clean for Android (NDK $(basename "$ndk"))"
else
    echo "FAIL go vet for Android, above"
    exit 1
fi

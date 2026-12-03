#!/usr/bin/env bash
set -euo pipefail

# NU-54V-DK Explicit-Serial Android Installer (P02 Phone & P04 Tablet)
# SAFETY INVARIANTS:
# - REFUSES to run without explicit `--serial <SERIAL>`
# - NEVER calls `./gradlew installDebug` (which installs on all attached devices)
# - Only runs `./gradlew :app:assembleDebug` + `adb -s <SERIAL> install -r`

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"

APP=""
SERIAL=""
DO_BUILD=0
DO_REVERSE=0

usage() {
  cat <<EOF
Usage: $(basename "$0") --app p02|p04 --serial <ADB_SERIAL> [--build] [--reverse]

Options:
  --app p02|p04        Target Android app (p02 = Phone Renter, p04 = Tablet Kiosk)
  --serial <SERIAL>    REQUIRED target adb device serial (check with: adb devices -l)
  --build              Build debug APK via './gradlew :app:assembleDebug' first
  --reverse            Setup 'adb -s <SERIAL> reverse' for ports 8081, 8090, 8091, 8092
  -h, --help           Show this help
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --app)
      shift
      APP="${1:-}"
      ;;
    --serial)
      shift
      SERIAL="${1:-}"
      ;;
    --build)
      DO_BUILD=1
      ;;
    --reverse)
      DO_REVERSE=1
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "ERROR: unknown argument: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
  shift
done

if [[ -z "$APP" ]]; then
  echo "ERROR: --app p02|p04 is required" >&2
  usage >&2
  exit 1
fi

if [[ -z "$SERIAL" ]]; then
  echo "ERROR: --serial <ADB_SERIAL> is REQUIRED (refusing implicit multi-device install)." >&2
  echo "Connected devices:" >&2
  adb devices -l >&2 || true
  exit 1
fi

case "$APP" in
  p02)
    ANDROID_DIR="${REPO_ROOT}/products/p02-user-app/android"
    PKG_NAME="com.nu54renter"
    ;;
  p04)
    ANDROID_DIR="${REPO_ROOT}/products/p04-merchant-kiosk/android"
    PKG_NAME="com.nu54kiosk"
    ;;
  *)
    echo "ERROR: --app must be 'p02' or 'p04' (got: $APP)" >&2
    exit 1
    ;;
esac

if ! command -v adb >/dev/null 2>&1; then
  echo "ERROR: adb not found in PATH" >&2
  exit 1
fi

# Verify exact serial is online and authorized (not offline/unauthorized)
DEVICE_STATE="$(adb devices | awk -v s="$SERIAL" '$1 == s {print $2; exit}')"
if [[ "$DEVICE_STATE" != "device" ]]; then
  echo "ERROR: target serial '${SERIAL}' is not in 'device' state (found: '${DEVICE_STATE:-absent}')." >&2
  adb devices -l >&2
  exit 1
fi

if [[ "$DO_BUILD" -eq 1 ]]; then
  echo "==> Building ${APP} debug APK via :app:assembleDebug (never installDebug)..."
  (
    cd "$ANDROID_DIR"
    ./gradlew :app:assembleDebug
  )
fi

APK_PATH="${ANDROID_DIR}/app/build/outputs/apk/debug/app-debug.apk"
if [[ ! -f "$APK_PATH" ]]; then
  echo "ERROR: APK not found at ${APK_PATH}" >&2
  echo "Hint: re-run with --build to run './gradlew :app:assembleDebug'" >&2
  exit 1
fi

echo "==> Installing ${APP} (${PKG_NAME}) onto explicit device ${SERIAL}..."
adb -s "$SERIAL" install -r "$APK_PATH"

if [[ "$DO_REVERSE" -eq 1 ]]; then
  echo "==> Setting up USB adb reverse tunnels on ${SERIAL} (8081, 8090, 8091, 8092)..."
  for port in 8081 8090 8091 8092; do
    adb -s "$SERIAL" reverse "tcp:${port}" "tcp:${port}"
  done
  adb -s "$SERIAL" reverse --list
fi

echo "DONE: ${APP} installed on ${SERIAL}."

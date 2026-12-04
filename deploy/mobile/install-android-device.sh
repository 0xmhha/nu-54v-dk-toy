#!/usr/bin/env bash
set -euo pipefail

# NU-54V-DK Explicit-Serial Android Installer (P02 Phone & P04 Tablet)
# SAFETY INVARIANTS:
# - REFUSES to install without explicit `--serial <SERIAL>` (unless `--build-only`)
# - NEVER calls `./gradlew installDebug` or `installCustom` (which install on all attached devices)
# - Only runs `./gradlew :app:assembleDebug` / `:app:assembleCustom` + `adb -s <SERIAL> install -r`

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"

APP=""
SERIAL=""
BUILD_TYPE="debug"
DO_BUILD=0
DO_BUILD_ONLY=0
DO_REVERSE=0
RERUN_JS_BUNDLE=0
MARKET_PROFILE=""
MARKET_PROFILE_SET=0
P03_PROFILE=""
P03_PROFILE_SET=0

usage() {
  cat <<EOF
Usage: $(basename "$0") --app p02|p04 [--serial <ADB_SERIAL> | --build-only] [options]

Options:
  --app p02|p04            Target Android app (p02 = Phone Renter, p04 = Tablet Kiosk)
  --serial <SERIAL>        REQUIRED target adb device serial unless --build-only (check: adb devices -l)
  --build-type debug|custom
                           Android build type (default: debug)
  --build                  Build APK via './gradlew :app:assemble<BuildType>' first
  --build-only             Build APK without requiring --serial / connected device (implies --build)
  --market-profile <STR>   Pass -Pnu54MarketProfile=<STR> (p02 only; defaults to \$NU54_MARKET_PROFILE)
  --p03-profile <STR>      Pass -Pnu54P03Profile=<STR> (p02 only; defaults to \$NU54_P03_PROFILE)
  --rerun-js-bundle        Force JS bundle regeneration via --rerun-tasks on createBundle<BuildType>JsAndAssets
  --reverse                Setup 'adb -s <SERIAL> reverse' for ports 8081, 8090, 8091, 8092
  -h, --help               Show this help
EOF
}

require_value() {
  if [[ $# -lt 2 || -z "${2:-}" ]]; then
    echo "ERROR: $1 requires a value" >&2
    usage >&2
    exit 1
  fi
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --app)
      require_value "$1" "${2:-}"
      APP="$2"
      shift 2
      ;;
    --serial)
      require_value "$1" "${2:-}"
      SERIAL="$2"
      shift 2
      ;;
    --build-type)
      require_value "$1" "${2:-}"
      BUILD_TYPE="$2"
      shift 2
      ;;
    --build)
      DO_BUILD=1
      shift
      ;;
    --build-only)
      DO_BUILD_ONLY=1
      DO_BUILD=1
      shift
      ;;
    --market-profile)
      require_value "$1" "${2:-}"
      MARKET_PROFILE="$2"
      MARKET_PROFILE_SET=1
      shift 2
      ;;
    --p03-profile)
      require_value "$1" "${2:-}"
      P03_PROFILE="$2"
      P03_PROFILE_SET=1
      shift 2
      ;;
    --rerun-js-bundle)
      RERUN_JS_BUNDLE=1
      shift
      ;;
    --reverse)
      DO_REVERSE=1
      shift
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
done

if [[ -z "$APP" ]]; then
  echo "ERROR: --app p02|p04 is required" >&2
  usage >&2
  exit 1
fi

case "$BUILD_TYPE" in
  debug)
    BUILD_CAP="Debug"
    ;;
  custom)
    BUILD_CAP="Custom"
    ;;
  *)
    echo "ERROR: --build-type must be 'debug' or 'custom' (got: $BUILD_TYPE)" >&2
    exit 1
    ;;
esac

case "$APP" in
  p02)
    ANDROID_DIR="${REPO_ROOT}/products/p02-user-app/android"
    BASE_PKG="com.nu54renter"
    SIGN_PREFIX="NU54_P02_CUSTOM"
    if [[ "$MARKET_PROFILE_SET" -eq 0 && -n "${NU54_MARKET_PROFILE:-}" ]]; then
      MARKET_PROFILE="${NU54_MARKET_PROFILE}"
      MARKET_PROFILE_SET=1
    fi
    if [[ "$P03_PROFILE_SET" -eq 0 && -n "${NU54_P03_PROFILE:-}" ]]; then
      P03_PROFILE="${NU54_P03_PROFILE}"
      P03_PROFILE_SET=1
    fi
    ;;
  p04)
    ANDROID_DIR="${REPO_ROOT}/products/p04-merchant-kiosk/android"
    BASE_PKG="com.nu54kiosk"
    SIGN_PREFIX="NU54_P04_CUSTOM"
    if [[ "$MARKET_PROFILE_SET" -eq 1 || "$P03_PROFILE_SET" -eq 1 ]]; then
      echo "ERROR: --market-profile and --p03-profile are only valid for --app p02" >&2
      exit 1
    fi
    ;;
  *)
    echo "ERROR: --app must be 'p02' or 'p04' (got: $APP)" >&2
    exit 1
    ;;
esac

if [[ "$BUILD_TYPE" == "custom" ]]; then
  PKG_NAME="${BASE_PKG}.custom"
else
  PKG_NAME="${BASE_PKG}"
fi

if [[ "$DO_BUILD_ONLY" -eq 0 && -z "$SERIAL" ]]; then
  echo "ERROR: --serial <ADB_SERIAL> is REQUIRED (refusing implicit multi-device install)." >&2
  echo "Connected devices:" >&2
  adb devices -l >&2 || true
  exit 1
fi

if [[ "$DO_BUILD_ONLY" -eq 1 && "$DO_REVERSE" -eq 1 ]]; then
  echo "ERROR: --reverse requires a target --serial and cannot be used with --build-only" >&2
  exit 1
fi

if [[ "$DO_BUILD" -eq 1 && "$BUILD_TYPE" == "custom" ]]; then
  MISSING_VARS=()
  for suffix in KEYSTORE STORE_PASSWORD KEY_ALIAS KEY_PASSWORD; do
    var_name="${SIGN_PREFIX}_${suffix}"
    if [[ -z "${!var_name:-}" ]]; then
      MISSING_VARS+=("$var_name")
    fi
  done
  if [[ ${#MISSING_VARS[@]} -gt 0 ]]; then
    echo "ERROR: missing required custom signing environment variable(s): ${MISSING_VARS[*]}" >&2
    exit 1
  fi
  keystore_var="${SIGN_PREFIX}_KEYSTORE"
  keystore_file="${!keystore_var}"
  if [[ ! -f "$keystore_file" ]]; then
    echo "ERROR: ${keystore_var} keystore file does not exist: ${keystore_file}" >&2
    exit 1
  fi
fi

if [[ "$DO_BUILD_ONLY" -eq 0 ]]; then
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
fi

if [[ "$DO_BUILD" -eq 1 ]]; then
  GRADLE_ARGS=()
  if [[ "$APP" == "p02" ]]; then
    if [[ "$MARKET_PROFILE_SET" -eq 1 ]]; then
      GRADLE_ARGS+=("-Pnu54MarketProfile=${MARKET_PROFILE}")
    fi
    if [[ "$P03_PROFILE_SET" -eq 1 ]]; then
      GRADLE_ARGS+=("-Pnu54P03Profile=${P03_PROFILE}")
    fi
  fi

  if [[ "$RERUN_JS_BUNDLE" -eq 1 ]]; then
    BUNDLE_TASK=":app:createBundle${BUILD_CAP}JsAndAssets"
    echo "==> Regenerating JS bundle via ${BUNDLE_TASK} --rerun-tasks..."
    (
      cd "$ANDROID_DIR"
      ./gradlew "$BUNDLE_TASK" --rerun-tasks "${GRADLE_ARGS[@]}"
    )
  fi

  ASSEMBLE_TASK=":app:assemble${BUILD_CAP}"
  echo "==> Building ${APP} (${BUILD_TYPE}) APK via ${ASSEMBLE_TASK}..."
  (
    cd "$ANDROID_DIR"
    ./gradlew "$ASSEMBLE_TASK" "${GRADLE_ARGS[@]}"
  )
fi

APK_PATH="${ANDROID_DIR}/app/build/outputs/apk/${BUILD_TYPE}/app-${BUILD_TYPE}.apk"
if [[ ! -f "$APK_PATH" ]]; then
  echo "ERROR: APK not found at ${APK_PATH}" >&2
  echo "Hint: re-run with --build --build-type ${BUILD_TYPE}" >&2
  exit 1
fi

if [[ "$DO_BUILD_ONLY" -eq 1 ]]; then
  echo "DONE: built ${APP} (${PKG_NAME}) APK at ${APK_PATH}"
  exit 0
fi

echo "==> Installing ${APP} (${PKG_NAME}, ${BUILD_TYPE}) onto explicit device ${SERIAL}..."
adb -s "$SERIAL" install -r "$APK_PATH"

if [[ "$DO_REVERSE" -eq 1 ]]; then
  echo "==> Setting up USB adb reverse tunnels on ${SERIAL} (8081, 8090, 8091, 8092)..."
  for port in 8081 8090 8091 8092; do
    adb -s "$SERIAL" reverse "tcp:${port}" "tcp:${port}"
  done
  adb -s "$SERIAL" reverse --list
fi

echo "DONE: ${APP} (${BUILD_TYPE}) installed on ${SERIAL}."

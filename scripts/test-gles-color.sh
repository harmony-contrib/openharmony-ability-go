#!/usr/bin/env bash
set -euo pipefail
ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
ABILITY_C_ROOT="${ABILITY_C_ROOT:-$ROOT_DIR/../openharmony-ability-c}"
source "$ABILITY_C_ROOT/scripts/sdk.sh"
SDK_NATIVE="$(find_ohos_native_sdk)"
TEST_DIR="$(mktemp -d "${TMPDIR:-/tmp}/ability-go-gles.XXXXXX")"
trap 'rm -rf "$TEST_DIR"' EXIT
"${CC:-clang}" -std=c11 -Wall -Wextra -Werror -Wno-unused-parameter \
 -fsanitize=address,undefined -fno-omit-frame-pointer \
 -I "$ABILITY_C_ROOT/ability/include" -I "$ROOT_DIR/internal/driver/cgo" \
 -idirafter "$SDK_NATIVE/sysroot/usr/include" \
 "$ROOT_DIR/tests/gles_color.c" "$ROOT_DIR/internal/driver/cgo/gles.c" -o "$TEST_DIR/test"
"$TEST_DIR/test"

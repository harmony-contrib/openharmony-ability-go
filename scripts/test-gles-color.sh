#!/usr/bin/env bash
set -euo pipefail
ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
if [[ -z "${ABILITY_C_ROOT:-}" ]]; then
  if [[ -f "$ROOT_DIR/../openharmony-ability-c/ability/include/oh_ability.h" ]]; then
    ABILITY_C_ROOT="$ROOT_DIR/../openharmony-ability-c"
  else
    GO_BIN="${GO:-${OHOS_GO_ROOT:+$OHOS_GO_ROOT/bin/go}}"
    GO_BIN="${GO_BIN:-go}"
    (cd "$ROOT_DIR" && GOTOOLCHAIN=local "$GO_BIN" mod download github.com/harmony-contrib/openharmony-ability-c >/dev/null 2>&1 || true)
    ABILITY_C_ROOT="$(cd "$ROOT_DIR" && GOTOOLCHAIN=local "$GO_BIN" list -m -f '{{.Dir}}' github.com/harmony-contrib/openharmony-ability-c)"
  fi
fi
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

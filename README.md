# OpenHarmony Ability Go

English | [简体中文](README.zh-CN.md)

Go native host runtime and UI framework adapters for OpenHarmony / HarmonyOS `UIAbility` and
`XComponent` (EGL / GLES 3), built on [OpenHarmony Ability C](https://github.com/harmony-contrib/openharmony-ability-c)
and the ArkTS host of [OpenHarmony Ability](https://github.com/harmony-contrib/openharmony-ability).
MyGo and Viva applications stay unmodified and target only platform-agnostic external host contracts;
all OpenHarmony platform code lives in the external adapters here.

**Status:** under development; internal contracts and adapter APIs are not yet stable. The current
toolchain and repository baseline (pinned `go-patch` `go1.27.3`, `openharmony-ability-c`, ArkTS host,
MyGo, and Viva revisions) is recorded in [docs/source-pins.json](docs/source-pins.json).

## Features

- **Framework-independent host contract (`internal/host`, `internal/services`, `internal/filewatch`):**
  zero cgo and zero UI-framework dependencies. Serializes lifecycle, surface generation validation,
  bounded task queues, coalesced frames (no idle polling timer), typed platform services, and native
  Linux/OHOS `inotify` directory/tree watching, reporting missing optional capabilities explicitly
  via `ErrUnsupported`.
- **Native GPU, typography, audio, and system driver (`internal/driver/cgo`, `internal/gpu`, `internal/typography`, `internal/driver/audio`):**
  lease-based EGL / GLES 3 context management with SDR, Display P3, and BT.2020 PQ negotiation plus
  independent SDR screenshots; native OHOS text shaping, glyph rasterization, and dynamic font
  registration; UTF-16 IME with screen-origin caret rects; OHAudio playback and microphone capture;
  AVPlayer and camera OES shared textures; and `@ohos.userIAM.userAuth` biometric/PIN authentication.
- **Full multi-touch and gesture dispatch (`internal/driver/cgo/touch_dispatch.h`):**
  expands ArkUI `XComponent` touch snapshots per contact for `MOVE` and `CANCEL` (clamped and
  deduplicated) with normalized pressure and per-window DPI scaling. Delivers raw `TouchDown` /
  `TouchMove` / `TouchUp` / `TouchCancel` plus two-finger `PointerZoom` (scale and clockwise
  rotation) for MyGo, and per-finger `PointerTouch` / `PointerID` plus `FramePresented` pacing for
  Viva (tap, slider drag, list fling, long-press context menus, and two-finger pinch zoom).
- **Independent UI framework adapters (`adapters/mygo`, `adapters/viva`):**
  separate Go modules activated via generic `-tags mygo_host` and `-tags viva_host` build tags.
  Reuses Ability C plugins for windows/multi-window, safe-area and keyboard insets, back-press
  interception, phone/tablet native navigation and tab bars (preserving desktop multi-window on
  2in1), underlay-composited embedded WebViews (custom schemes, DevTools, print), clipboard, native
  drag-and-drop, notifications, menus/status bar/global shortcuts, accessibility trees, file dialogs,
  and deep links.

## Architecture

```text
Go application (unchanged App.Run / ui.Run / widgets)
    │ generic host contracts (-tags mygo_host / -tags viva_host)
    ▼
adapters/mygo                    adapters/viva
    │                                │
    └───────────────┬────────────────┘
                    ▼
internal/host · internal/services · internal/filewatch   (pure Go, no cgo)
                    │
                    ▼
internal/driver/cgo · gpu · typography · audio           (EGL/GLES 3, IME, N-API)
                    │
                    ▼
native/ (libentry.so) ──► openharmony-ability-c + plugins ──► NativeAbility / XComponent
```

One native module owns a single Ability C state and one serialized `host.Session`. N-API values
never escape main-thread callbacks; borrowed C strings and buffers are copied before callbacks
return; Go pointers are never retained in C.

### Repository layout

| Path | Responsibility |
| --- | --- |
| `internal/host`, `internal/services`, `internal/filewatch` | Framework-independent serialized session, input, surface generations, typed services, and `inotify` watcher |
| `internal/driver/cgo`, `internal/gpu`, `internal/typography`, `internal/driver/audio` | Ability C bridge, multi-touch expander, EGL/GLES 3 leases, OHOS shaping/fonts, IME, OHAudio, UserAuth, AVPlayer/camera |
| `adapters/mygo`, `adapters/viva` | Independent Go modules implementing `mygo_host` and `viva_host` |
| `cmd/ability-go` | CLI builder that cross-compiles Go c-archives and links `libentry.so` from the Go module cache |
| `native/` | CMake project and N-API `entry` library linking `libgoapp.a` and Ability C plugins |
| `examples/mygo`, `examples/viva`, `examples/hap` | Standalone MyGo/Viva Go demos and DevEco HAP host project |
| `tests/` | Host-runnable C tests (`gles_color.c` for EGL/color leases, `touch_dispatch.c` for multi-touch expansion) |

## Quick start

Install DevEco Studio (OpenHarmony API 26 native SDK, Hvigor, JDK), the packaged
[go-patch](https://github.com/openharmony-command-package/go-patch) Go toolchain (`go1.27.3`), and
`ohpm-rs`. Go framework dependencies (MyGo and Viva) are pinned via remote Git module replacements
so local `mygo`/`viva` clones are **not** required. See [getting started](docs/getting-started.md)
for a complete from-zero setup and standalone app walkthrough, or [development guide](docs/development.md).

Keep the three `harmony-contrib` repositories in sibling directories (or override paths with environment variables):

```text
workspace/
├── openharmony-ability-go/   # this repository
├── openharmony-ability-c/    # Ability C runtime and native plugins
└── openharmony-ability/      # matching ArkTS host and plugin HAR sources
```

Run from this repository root:

```bash
export OHOS_GO_ROOT=/path/to/go-patch/go

# 1. Build Go c-archive and link examples/hap/entry/libs/arm64-v8a/libentry.so
python3 scripts/build-native.py --example mygo --arch arm64

# 2. Package HAP, install, and launch on an explicit hdc target
#    (emulators accept unsigned HAPs; real devices require local signing + --signed)
ABILITY_ARKTS_ROOT=/path/to/openharmony-ability \
  python3 scripts/build-hap.py --target 127.0.0.1:5555

# 3. Verify rendering, resize, and background/resume lifecycle on an emulator
python3 scripts/verify-emulator.py --target 127.0.0.1:5555 \
  --restart --resize --background --name mygo-demo
```

Real devices require local signing in `examples/hap/build-profile.json5` (pass `--signed` to
`scripts/build-hap.py`). Never commit signing credentials or generated `BuildProfile.ets`, `build/`,
or `evidence/` outputs.

## Embed in a Go application

On OpenHarmony, Go runs as a N-API shared library loaded by `NativeAbility` (`func main()` is not
called by the host). Register your application entry directly from `func init()` (see
[docs/getting-started.md](docs/getting-started.md) for the complete zero-clone setup guide):

```go
//go:build openharmony && cgo

package main

import (
	myapp "github.com/egoist/mygo"
	myui "github.com/egoist/mygo/ui"
	ohos "github.com/harmony-contrib/openharmony-ability-go/adapters/mygo"
)

func init() {
	ohos.Register("mygo", func() error {
		content := myui.View(func(c *myui.Context) {
			myui.Column(c).Fill().Center().Children(func() {
				myui.Text(c, "Hello MyGo on OpenHarmony").FontSize(24)
			})
		})
		myapp.App.WhenReady(func() {
			myapp.NewWindow(myapp.WindowOptions{Title: "MyGo", Width: 640, Height: 480, Content: content})
		})
		return myapp.App.Run()
	})
}

func main() {}
```

Build and link `libentry.so` directly from the Go module cache (no manual source-repo clones):

```bash
"$OHOS_GO_ROOT/bin/go" run github.com/harmony-contrib/openharmony-ability-go/cmd/ability-go build \
  -arch arm64 \
  -o ../hap/entry/libs/arm64-v8a/libentry.so \
  .
```

- **MyGo:** build with `-tags mygo_host` (registers via `github.com/egoist/mygo/host.Use`; see [adapters/mygo/README.md](adapters/mygo/README.md)).
- **Viva:** import `adapters/viva` and build with `-tags viva_host` (registers via `github.com/vivaui/viva/host.Use`; see [adapters/viva/README.md](adapters/viva/README.md)).
- In hosted mode, `App.Run` / `ui.Run` / `RunCanvas` registers the app and returns immediately while
  the Ability host owns the application lifecycle until exit.

## Build options and environment variables

| Option / variable | Default | Purpose |
| --- | --- | --- |
| `--example` (`build-native.py`) | `mygo` | Target app (`mygo`, `viva`, or any upstream `-overlay` example below) |
| `--arch` (`build-native.py`) | `arm64` | Target ABI: `arm64` (`arm64-v8a`) or `amd64` (`x86_64`) |
| `--target` (`build-hap.py`) | none | Explicit `hdc` target serial/address for install and launch |
| `--signed` (`build-hap.py`) | off | Require and verify `entry-default-signed.hap` for real devices |
| `OHOS_GO_ROOT` | required | Packaged `go-patch` toolchain root containing `BUILD-INFO.json` |
| `DEVECO_STUDIO_HOME` / `OHOS_NDK_HOME` | DevEco default | DevEco Studio `Contents` directory or OpenHarmony native SDK |
| `ABILITY_C_ROOT` | `../openharmony-ability-c` | Path to `openharmony-ability-c` |
| `ABILITY_ARKTS_ROOT` | `../openharmony-ability` | Path to ArkTS `native_ability` and `plugins/` HAR sources |
| `MYGO_ROOT` / `VIVA_ROOT` | auto-resolved | Optional override for MyGo / Viva checkout paths |

## Examples and verification

| Example | Source | Purpose | Native build |
| --- | --- | --- | --- |
| `mygo` | [examples/mygo](examples/mygo/main.go) | Standalone MyGo native UI + video demo | `scripts/build-native.py --example mygo` |
| `viva` | [examples/viva](examples/viva/main.go) | Standalone Viva native UI + clipboard demo | `scripts/build-native.py --example viva` |
| `mygo-counter`, `mygo-gallery`, `mygo-text-input`, `mygo-tabs`, `mygo-embed-webview`, `mygo-music` | Upstream MyGo (`-overlay`) | Unmodified upstream MyGo examples (navigation tabs, embedded WebView, gallery, audio) | `scripts/build-native.py --example mygo-tabs` |
| `viva-hello`, `viva-textfield`, `viva-input`, `viva-webview` | Upstream Viva (`-overlay`) | Unmodified upstream Viva guide examples | `scripts/build-native.py --example viva-webview` |

Run host-side Go and C verification suites without an OpenHarmony device:

```bash
go test -race ./... && go vet ./...
(cd adapters/mygo && go test -race -tags mygo_host ./... && go vet -tags mygo_host ./...)
(cd adapters/viva && go test -race -tags viva_host ./... && go vet -tags viva_host ./...)
bash scripts/test-gles-color.sh
clang -std=c11 -Wall -Wextra -Werror -fsanitize=address,undefined \
  -I internal/driver/cgo -I ../openharmony-ability-c/ability/include \
  tests/touch_dispatch.c -lm -o /tmp/test_touch_dispatch && /tmp/test_touch_dispatch
```

Both `arm64-v8a` and `x86_64` native builds are verified on macOS, and rendering, lifecycle,
multi-touch, pinch zoom/rotation, fling scrolling, and long-press context menus have been verified on
real HarmonyOS hardware (`ALN-AL00`, `arm64-v8a`, API 26) as well as emulators. Optional system
services (such as microphone capture or biometric UserAuth) depend on device support and declared
app permissions (`ohos.permission.MICROPHONE`, `ohos.permission.ACCESS_BIOMETRIC`).

## Documentation

| Topic | Document |
| --- | --- |
| From-zero setup, standalone project creation, and troubleshooting | [docs/getting-started.md](docs/getting-started.md) |
| Two-layer architecture and Ability C plugin reuse | [docs/architecture.md](docs/architecture.md) |
| Source layout, environment setup, tests, and HAP packaging | [docs/development.md](docs/development.md) |
| Pinned toolchain and companion repository revisions | [docs/source-pins.json](docs/source-pins.json) |
| MyGo OHOS adapter details | [adapters/mygo/README.md](adapters/mygo/README.md) |
| Viva OHOS adapter details | [adapters/viva/README.md](adapters/viva/README.md) |

## License

Project-owned code is licensed under the [Apache License 2.0](LICENSE); see [NOTICE](NOTICE).
Third-party code, adapted shaders, and DevEco template resources retain their respective licenses;
see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) and `licenses/`.

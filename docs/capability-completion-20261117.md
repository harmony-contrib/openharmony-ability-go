# Viva / MyGo Platform Capability Completion (2026-11-17)

This note records the cross-layer completion of Viva and MyGo platform capabilities on OpenHarmony API 26 (`2in1` / `PCEMU-FD00`, arm64) and explicit `ErrUnsupported` SDK boundaries where the public normal-app OpenHarmony SDK provides no equivalent capability.

Machine-readable build checksums, commands, and runtime verification results are recorded in [validation-capabilities-20261117.json](validation-capabilities-20261117.json).

## 1. Cross-Layer Implementation Summary

### Upstream Custom-Backend Contracts (No OHOS Dependencies)
- **`viva` (`main`)** (`app/backend.go`): exposed generic `BackendMenuBarMenu`, `BackendMenuBarItem`, `BackendPointerCancel`, and `BackendWindowPreview` aliases/constants on the custom-backend surface.
- **`mygo` (`main`)** (`backend/input.go`, `backend/watch.go`): exposed generic `KeyCodeForDOM`, `KeyCodeForEvdev`, `FileWatchDriver`, and `NewFileWatch` on the public backend contract.

### ArkTS + Rust Plugins (`openharmony-ability`, `codex/complete-platform-capabilities`)
- **`plugin-files`** (`plugins/files/src/main/ets/FilesPlugin.ets`): implemented UTD file icon extraction (`fileManagerService.getFileIcon` + `resourceManager` / `getSysResourceManager` / `application.createPluginModuleContext` / `application.createModuleContext` / `DrawableDescriptor.getPixelMap` / ArkUI `ComponentSnapshot` fallback -> PNG encoding) and move-to-trash (`fileManagerService.deleteToTrash`).
- **`plugin-system-state`** (`plugins/system-state/src/main/ets/SystemStatePlugin.ets`, `plugins/system-state/src/main/ets/NowPlayingController.ets`): implemented `get-locale-region`, `set-app-preferred-language`, `get-package-info`, `get-network-status`, `get-power-status`, `request-suspend-delay`, `cancel-suspend-delay`, `set-now-playing`, and system state change notifications.
- **`plugin-window`** (`plugins/window/src/main/ets/WindowPlugin.ets`): implemented `set-privacy-mode`, `set-shadow-radius` (treating the UIAbility main window as system-managed and handling error codes `1300004`/`801`), `get-title-button-rect` (`win.getTitleButtonRect()` with `801`/`1300004` zero-rect fallback), and `set-input-region`.
- **`plugin-webview`** (`plugins/webview/src/main/ets/WebviewPlugin.ets`):
  - Added `evaluateAsyncScript` (using `WebviewController.runJavaScript` + JSON string decoding), `serializeState` / `restoreState`, and `setAudioMuted`.
  - Added `.id(...)`, `.focusable(true)`, `UIContext.getFocusController().requestFocus(...)` + `controller.requestFocus()` on `Web` components for bidirectional ArkUI <-> Chromium focus transfer.
  - Initialized the Web engine via `ensureWebEngineInitialized(context)` ahead of `default-*` cookie/storage/cache operations (`default-cookies`, `default-set-cookie`, `default-clear-cookies`, `default-clear-resource-cache`, `default-clear-web-storage`, `default-clear-http-auth`), and updated teardown to call `deleteJavaScriptRegister`.

### C Core & Facades (`openharmony-ability-c`, `main`)
- Regenerated plugin facades from `tools/plugin-contracts.json` (`23` plugins, `263` objects, `42` events), covering `files`, `system-state`, `webview`, and `window`.
- Added `ability/src/focus.c` (`OHAbility_FocusSurface`) with `dlopen("libace_ndk.z.so", RTLD_LAZY | RTLD_LOCAL)` fallback when `dlsym(RTLD_DEFAULT, "OH_ArkUI_FocusRequest")` cannot see symbols under `RTLD_LOCAL` N-API loading, verified with `tests/focus.c`.

### Go Services, Drivers & Adapters (`openharmony-ability-go`, `main`)
- **Core / CGo / Permissions / Probes**:
  - [internal/services/platform_extras.go](../internal/services/platform_extras.go), [internal/services/plugins.go](../internal/services/plugins.go), [internal/driver/cgo/extras.go](../internal/driver/cgo/extras.go) (including `suspendDelays` opaque string ID <-> integer handle mapping), [internal/driver/cgo/focus.go](../internal/driver/cgo/focus.go), and [internal/filewatch/replace.go](../internal/filewatch/replace.go).
  - [examples/hap/entry/src/main/module.json5](../examples/hap/entry/src/main/module.json5): declared `ohos.permission.KEEP_BACKGROUND_RUNNING`, `ohos.permission.PRIVACY_WINDOW`, and `ohos.permission.GET_FILE_ICON`.
  - [internal/validation/services.go](../internal/validation/services.go) & [internal/validation/mainline.go](../internal/validation/mainline.go): added `extrasProbe` (`SystemDetails`, `FileManager`, `WindowControls`, `EphemeralWebStore`), `WebViewControls` checks (`WebViewEvaluateAsyncScript`, `SetWebViewAudioMuted`, `WebViewSerializeState` / `WebViewRestoreState`), and `waitWebFocusState` focus-IPC polling.
- **Viva Adapter (`adapters/viva/internal/backend/`)**:
  - Added `CapabilityPageVisibility`, `CapabilityFileDrop`, `CapabilitySystemProxy` ([extended_services.go](../adapters/viva/internal/backend/extended_services.go)).
  - Implemented `FileIcon`, locale-region prioritization (`LocaleRegion`), titlebar insets (`WindowTitleButtonRect`), window positioning/sizing/always-on-top ([desktop.go](../adapters/viva/internal/backend/desktop.go), [services.go](../adapters/viva/internal/backend/services.go)).
  - Implemented drag-preview capability, quit-request & reopen handlers, unified open-file / open-URL delivery, `SetMenuBar` shortcut bridging, panel/preview window configuration & placement (`placePanel`), focus-loss panel dismissal & click counting, screen pointer coordinates, backdrop change sync, and full keyboard/visibility/activation event delivery ([application.go](../adapters/viva/internal/backend/application.go), [multi_window.go](../adapters/viva/internal/backend/multi_window.go), [viva.go](../adapters/viva/internal/backend/viva.go)).
- **MyGo Adapter (`adapters/mygo/internal/backend/`)**:
  - Added Linux `inotify` directory watching ([watch_linux.go](../adapters/mygo/internal/backend/watch_linux.go), [watch_other.go](../adapters/mygo/internal/backend/watch_other.go)).
  - Wired expanded desktop, WebView controls/ephemeral store, system details, window controls, and input/clipboard capabilities alongside explicit unit coverage in [capabilities_extra_test.go](../adapters/mygo/internal/backend/capabilities_extra_test.go) and Viva's [capabilities_extra_test.go](../adapters/viva/internal/backend/capabilities_extra_test.go).

## 2. Explicit `ErrUnsupported` Boundaries (Public Normal-App SDK Constraints)

Where the public normal-app OpenHarmony API 26 SDK lacks an equivalent capability or permissionless API, adapters fail explicitly with `app.ErrUnsupported` / `backend.ErrUnsupported` / `host.ErrUnsupported` rather than stubbing success:

- **Application / Window Surfaces**: startup arguments for open-at-login; custom taskbar progress (`SetProgress`); offscreen render surface creation when unavailable; native text shaping / unbridged native view compositing in Viva; save-dialog custom checkboxes; global status-bar/shortcut/autostart backends when the underlying host platform interface is absent.
- **File Watching (MyGo)**: non-directory or recursive subtree targets (`t.Subtree || !t.Directory`) return `backend.ErrUnsupported`; non-Linux targets fall back to `backend.ErrUnsupported` in [watch_other.go](../adapters/mygo/internal/backend/watch_other.go).
- **WebView Data Stores (MyGo)**: persistent isolated data stores (`Ephemeral: false`), more than one simultaneous ephemeral store (ArkWeb supports only one `incognitoMode` partition), selective CacheStorage / ServiceWorker / HSTS / media-key deletion, and split localStorage vs. IndexedDB deletion (`WebStorage.deleteAllData` clears both together) explicitly return `backend.ErrUnsupported`.

## 3. Representative Gate & Standalone Validation Summary

All packages were validated on emulator `127.0.0.1:16110` (`PCEMU-FD00`, OpenHarmony arm64 API 26):

| Cycle / Target | `hapSha256` | `librarySha256` | Outcome |
| --- | --- | --- | --- |
| `integration` Attempt 1 | `dfe3c1181cc209b1d43379e144b44d8327efd6e088d86fb8615acdc234e27661` | `82a95fa8240bac61bdac67eb21aac9afbf5d2df24a56fe1d156de4b22ed0861c` | Failed (`request-suspend-delay` int parse; `OH_Ability_FocusSurface` `RTLD_LOCAL` lookup) |
| `integration` Attempt 2 | `be13c1a2ccf5bfdd14400226c28e383ebba5ded501e665e5a92c696c941a58b3` | `783eec4373cd6105b99fe4e97ccd40caa21c5e81650a117b191fea0a0879815f` | Failed (`file-icon` cross-bundle resource lookup; `mainline web focus state: "false"`) |
| `integration` Attempt 3 | `d97ed5b68aa28c9f2d8a8ab64a3b78292b3591a3f47b3748fa0c473a1770a4f3` | `349b11e6c9259c4637423254c5fac1eedba6c0796c13bfe8f0d6879aa6baa919` | Failed (`mainline async eval` via `runJavaScriptExt`; `extras` & focus already passed) |
| **`integration` Attempt 4 (`mygo` + `viva`)** | `70f456d85330b78e8f303ae986d77e79aa67d6f5dfaec0b5b98f6fb5ba0f6cb2` | `349b11e6c9259c4637423254c5fac1eedba6c0796c13bfe8f0d6879aa6baa919` | **PASS** (`integration-mygo` & `integration-viva`, `extras=1`, `web-controls=1`, `error=""`) |
| `ability` (standalone arm64) | `c2bdfa2d8c7cb8537ba0415828a5e0ae229b8862f3bb30c71dc2cef6e83813c1` | `bdfa9e30b03c90b44bccf3431691cac3aabe0edcc81d42f3ecb50fe97f936d96` | **PASS** (`frames=3 -> 15`, `extras=1`, `web-controls=1`) |
| `mygo-counter` (standalone arm64) | `4b43bea2220cbd6ba2977fe07a14ff181174446978edd0588200701ca621c435` | `2120e540395ee503729aa67dbdbab61934756d9fd58f088382a28c0f19a569ab` | **PASS** (`frames=2 -> 8`, `extras=1`, `web-controls=1`) |
| `viva-hello` (standalone arm64) | `76e7342616f2db525790b28fc7a83eed209f942de167b951d57d33fe9487829b` | `c4312300c277a13e103efca21a75b8c54105ea0b768ea582a93cb68f1b5ed843` | **PASS** (`frames=3 -> 12`, `extras=1`, `web-controls=1`) |
| `mygo-text-input` (standalone arm64) | `6c9893bce492b251bbea0daf4545a84c2ddf66ad7d7ca39ec7c8373138b96e41` | `3b980df08c859acfd4003b728d79d489fca1c1464333d8ca0f531d9e8bd85734` | **PASS** (`frames=3 -> 11`, `extras=1`, `web-controls=1`) |
| `viva-textfield` (standalone arm64) | `ee6c1817c4109cff967386b0ae5301b59c55bd8b67a6751b95c9884e33a61c58` | `ce50de84d8427e20d559cc1b07a3cb2c756b0c60bfd98070e1c7769b2f33854c` | **PASS** (`frames=3 -> 14`, `extras=1`, `web-controls=1`) |
| `integration-restored` | `4633c4f4f118e1c958223243b65a88ad1dcd7f701cdd2006d89f31813fb4010f` | `957059acae2267d723c9a770b3b5899369ceb89b187168c7e3abd98358866617` | **PASS** (`frames=2`, `extras=1`, `web-controls=1`) |

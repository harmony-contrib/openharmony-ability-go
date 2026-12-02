# OpenHarmony Ability Go

Two layers: `internal/host` and optional `internal/services` provide framework-independent
OHOS access; `adapters/` contains independent Go modules for specific UI frameworks.
Application-facing adapter packages expose registration and typed options, not raw
native APIs. Host contracts have no cgo or UI dependencies. Only the internal
native driver, framework-owned renderer, and HAP entry contain C interop.
OHOS artifacts use the pinned openharmony-command-package/go-patch toolchain.

Keep one Ability C state per native module. Never retain napi values across
callbacks or threads. Copy borrowed event strings; never retain Go pointers in C.
Dispatch framework events serially. Empty sessions arm no polling timer. Frame
requests coalesce. Surface generations reject stale buffers after resize/detach.
Optional services stay opt-in and report unsupported capabilities explicitly.
Reuse matching Ability C plugins instead of duplicating service implementations.
Framework cores must use generic host/backend contracts (`mygo_host` / `viva_custom_backend`)
and contain no OHOS code.

Always pass an explicit `--target` to `hdc` commands. Signing configurations and
credentials remain local and ignored—never commit credentials or generated
`BuildProfile.ets` / `build/` / `evidence/` artifacts.

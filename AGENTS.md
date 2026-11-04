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
Framework cores must use generic custom backend contracts and contain no OHOS code.

Validate host lifecycle/concurrency tests and run all three HAP examples on the
explicitly selected device and emulator. Record artifact hashes, inputs, and
observed results; distinguish build success from runtime validation. Signing
configuration and credentials are local and ignored. Never commit credentials.

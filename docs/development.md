# 开发与构建指南

## 源码布局

`adapters/` 与 `examples/` 通过相对 `replace` 指向带通用后端扩展的框架 fork（支持 `openharmony-ability-go` 位于 `project/ohos-rs/` 或 `project/southorange/`）：

```text
project/
  southorange/
    mygo/                         # 含 mygo_host / package host 扩展
    viva/                         # 含 viva_host / package host 扩展
  ohos-rs/
    openharmony-ability-go/       # 本仓库
    openharmony-ability-c/        # Ability C 宿主与插件
    openharmony-activity/         # NativeAbility 及 ArkTS 插件 HAR
```

各仓库推荐版本见 [source-pins.json](source-pins.json)。构建脚本支持通过环境变量覆盖路径：

- `OHOS_GO_ROOT`：打包好的 [go-patch](https://github.com/openharmony-command-package/go-patch) 工具链目录（包含 `BUILD-INFO.json`、`bin/go`、`ohos-scripts/cc-arm64`）
- `DEVECO_STUDIO_HOME` / `OHOS_NDK_HOME`：DevEco Studio `Contents` 目录或 native SDK 路径
- `ABILITY_C_ROOT`：`openharmony-ability-c` 路径
- `ABILITY_ARKTS_ROOT`：`openharmony-ability`（ArkTS 宿主与 `plugins/`）路径
- `MYGO_ROOT` / `VIVA_ROOT`：可选覆盖 `mygo` / `viva` 路径

HAP 工程依赖 `workspace:*`，需使用 `ohpm-rs` 安装依赖。

## 本地检查

```sh
export OHOS_GO_ROOT=/path/to/go-patch/go
export GOTOOLCHAIN=local

"$OHOS_GO_ROOT/bin/go" test -race ./...
"$OHOS_GO_ROOT/bin/go" vet ./...
(cd adapters/mygo && "$OHOS_GO_ROOT/bin/go" test -mod=readonly -race -tags mygo_host ./... && "$OHOS_GO_ROOT/bin/go" vet -tags mygo_host ./...)
(cd adapters/viva && "$OHOS_GO_ROOT/bin/go" test -mod=readonly -race -tags viva_host ./... && "$OHOS_GO_ROOT/bin/go" vet -tags viva_host ./...)
bash scripts/test-gles-color.sh
```

框架侧通用后端契约见 MyGo 与 Viva 各自的 `docs/host-backends.md`。

## 构建与运行 HAP

```sh
# 1. 编译 Go 静态库并链接 entry/libs/arm64-v8a/libentry.so（--example mygo 或 viva）
python3 scripts/build-native.py --example mygo --arch arm64

# 2. 打包并在指定设备/模拟器上安装启动（模拟器直接用 unsigned HAP）
ABILITY_ARKTS_ROOT=/path/to/openharmony-ability \
  python3 scripts/build-hap.py --target 127.0.0.1:5555

# 3. 模拟器生命周期与渲染验证
python3 scripts/verify-emulator.py --target 127.0.0.1:5555 \
  --restart --resize --background --name mygo-emu
```

真机需在本地配置 `examples/hap/build-profile.json5` 签名后运行 `python3 scripts/build-hap.py --signed --target <device>`。**切勿提交签名配置、凭证或 Hvigor 生成的 `BuildProfile.ets` / `build/` / `evidence/`。**

# 开发与构建指南

> 如果你是第一次接触本项目或需要从 0 搭建独立应用，请先阅读 [从 0 开始搭建与开发指南](getting-started.md)。

## 依赖与环境

本仓库支持**零额外仓库克隆**构建与单测：

- **Go 依赖（`openharmony-ability-c`、`mygo`、`viva`）**：通过 `go.mod` 从 Go module cache 自动拉取，无需本地克隆底层仓库。
- **ArkTS 宿主与插件 HAR（`@ohos-rs/ability` 及 `@ohos-rs/ability-plugin-*`）**：[examples/hap/entry/oh-package.json5](../examples/hap/entry/oh-package.json5) 直接引用已发布的 OHPM 包，通过 DevEco Studio 自带的 `ohpm` 自动安装，无需本地克隆 `openharmony-ability` 或安装 `ohpm-rs`。

各依赖的基线版本与提交见 [source-pins.json](source-pins.json)。构建脚本支持通过环境变量覆盖路径：

- `OHOS_GO_ROOT`：打包好的 [go-patch](https://github.com/openharmony-command-package/go-patch) 工具链目录（包含 `BUILD-INFO.json`、`bin/go`、`ohos-scripts/cc-arm64`）
- `DEVECO_STUDIO_HOME` / `OHOS_NDK_HOME`：DevEco Studio `Contents` 目录或 native SDK 路径
- `OHPM`：可选，覆盖 `ohpm` 可执行文件路径（默认自动使用 DevEco Studio 内置 `tools/ohpm/bin/ohpm`）
- `ABILITY_C_ROOT`：可选，默认优先使用同级 `../openharmony-ability-c`（便于联调本地改动），未找到时自动回退到 Go module cache
- `MYGO_ROOT` / `VIVA_ROOT`：可选，仅在本地修改框架源码或构建 `ORIGINALS` 上游示例（`mygo-*` / `viva-*`）时覆盖本地路径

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

代码格式要求：

- Go 文件：`gofmt`
- C/H 文件：`clang-format`（使用根目录 [`.clang-format`](../.clang-format)，保留 `//go:build` 标签与 include block 顺序）

框架侧通用后端契约见 MyGo 与 Viva 各自的 `docs/host-backends.md`。

## 构建与运行 HAP

```sh
# 1. 编译 Go 静态库并链接 entry/libs/arm64-v8a/libentry.so（--example mygo 或 viva）
python3 scripts/build-native.py --example mygo --arch arm64

# 2. 安装 OHPM 依赖、打包 HAP 并在指定设备/模拟器上安装启动（模拟器直接用 unsigned HAP）
python3 scripts/build-hap.py --target 127.0.0.1:5555

# 3. 模拟器生命周期与渲染验证
python3 scripts/verify-emulator.py --target 127.0.0.1:5555 \
  --restart --resize --background --name mygo-emu
```

真机需在本地配置 `examples/hap/build-profile.json5` 签名后运行 `python3 scripts/build-hap.py --signed --target <device>`。**切勿提交签名配置、凭证或 Hvigor 生成的 `BuildProfile.ets` / `build/` / `evidence/`。**

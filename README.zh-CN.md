# OpenHarmony Ability Go

[English](README.md) | 简体中文

面向 OpenHarmony / HarmonyOS `UIAbility` 与 `XComponent`（EGL / GLES 3）的 Go 原生宿主运行时与
UI 框架适配器，基于 [OpenHarmony Ability C](https://github.com/harmony-contrib/openharmony-ability-c)
并复用 [OpenHarmony Ability](https://github.com/harmony-contrib/openharmony-ability) 的 ArkTS 宿主与插件契约。
MyGo 与 Viva 仅依赖各自平台无关的外部宿主契约，业务代码无需改动，所有 OpenHarmony 平台实现留在外部适配器中。

**项目状态：**仍在开发中，内部契约与适配器 API 尚未稳定。当前工具链与关联仓库基线（固定版本
`go-patch` `go1.27.3`、`openharmony-ability-c`、ArkTS 宿主、MyGo 与 Viva 提交）记录在
[docs/source-pins.json](docs/source-pins.json)。

## 功能

- **框架无关的宿主契约（`internal/host`、`internal/services`、`internal/filewatch`）：**
  零 cgo、零 UI 框架依赖。统一负责串行生命周期与事件分发、Surface 世代校验、有界任务队列、帧请求合并（空闲无轮询定时器）、类型化系统服务以及原生 Linux/OHOS `inotify` 目录与目录树监听；缺失的可选能力显式返回 `ErrUnsupported`。
- **原生图形、文本、音视频与系统驱动（`internal/driver/cgo`、`internal/gpu`、`internal/typography`、`internal/driver/audio`）：**
  基于互斥租约的 EGL / GLES 3 上下文管理，支持 SDR、Display P3 与 BT.2020 PQ 输出协商及独立 SDR 截图；OHOS 原生字体排版、字形光栅化与动态注册；基于实际屏幕原点的 UTF-16 IME；OHAudio 音频播放与麦克风采集；AVPlayer 与摄像头 OES 共享纹理；`@ohos.userIAM.userAuth` 生物/PIN 系统认证。
- **完整多指触控与手势派发（`internal/driver/cgo/touch_dispatch.h`）：**
  对 ArkUI `XComponent` 触点快照按活跃触点展开 `MOVE` 与 `CANCEL`（含上限钳制与同帧去重），支持归一化压力与子窗口 DPI 缩放。MyGo 侧提供原始 `TouchDown`/`TouchMove`/`TouchUp`/`TouchCancel` 与双指 `PointerZoom`（缩放与顺时针旋转）；Viva 侧透传逐指 `PointerTouch`/`PointerID` 及 `FramePresented` 帧节奏回调，完整支持点击、滑块拖动、列表惯性 Fling、长按菜单与双指捏合缩放。
- **独立的 UI 框架适配器（`adapters/mygo`、`adapters/viva`）：**
  独立 Go module，通过通用 `-tags mygo_host` 与 `-tags viva_host` 接入框架。复用 Ability C 插件提供主/子多窗口、安全区与键盘 Insets、系统返回拦截、手机/平板原生导航栏与 TabBar（2in1 桌面保持多窗口）、内嵌 WebView 底层打洞合成（自定义协议、DevTools、打印）、剪贴板、原生拖放、通知、菜单/状态栏/全局快捷键、无障碍语义树、文件选择/保存对话框与 Deep Link。

## 架构

```text
Go 业务应用（原有 App.Run / ui.Run / 控件代码保持不变）
    │ 通用宿主契约（-tags mygo_host / -tags viva_host）
    ▼
adapters/mygo                    adapters/viva
    │                                │
    └───────────────┬────────────────┘
                    ▼
internal/host · internal/services · internal/filewatch   （纯 Go，无 cgo）
                    │
                    ▼
internal/driver/cgo · gpu · typography · audio           （EGL/GLES 3、IME、N-API）
                    │
                    ▼
native/ (libentry.so) ──► openharmony-ability-c + 插件 ──► NativeAbility / XComponent
```

每个 native module 仅持有一个 Ability C 状态与一个串行 `host.Session`。N-API 值不跨主线程回调保留；C 层借用字符串与缓冲区在回调返回前复制为 Go 自有数据；C 层不长期持有 Go 指针。

### 目录结构

| 路径 | 职责 |
| --- | --- |
| `internal/host`、`internal/services`、`internal/filewatch` | 框架无关的串行会话调度、输入归一化、Surface 世代、类型化服务与原生 `inotify` 监听 |
| `internal/driver/cgo`、`internal/gpu`、`internal/typography`、`internal/driver/audio` | Ability C 桥接、多指触控展开、EGL/GLES 3 租约、系统排版字体、IME、OHAudio、UserAuth、AVPlayer/摄像头 |
| `adapters/mygo`、`adapters/viva` | 独立 Go module，分别实现 `mygo_host` 与 `viva_host` 后端 |
| `cmd/ability-go` | 一键构建工具：自动从 Go module cache 交叉编译 Go 静态库并链接 `libentry.so` |
| `native/` | CMake 工程与 N-API `entry` 动态库入口（链接 `libgoapp.a` 与 Ability C 插件） |
| `examples/mygo`、`examples/viva`、`examples/hap` | MyGo / Viva 独立 Go 示例与 DevEco HAP 宿主工程 |
| `tests/` | 脱离设备的 C 单元测试（EGL 色彩/租约 `gles_color.c`、多指触控展开 `touch_dispatch.c`） |

## 快速开始

需安装 DevEco Studio（含 OpenHarmony API 26 native SDK、Hvigor、JDK）、打包好的
[go-patch](https://github.com/openharmony-command-package/go-patch) Go 工具链（`go1.27.3`）以及
`ohpm-rs`。Go 框架依赖（MyGo / Viva）已通过远程 Git 模块版本锁定，**无需本地 clone `mygo`/`viva`**；完整从 0 搭建与独立项目创建步骤见[从 0 开始指南](docs/getting-started.md)。

将三个 `harmony-contrib` 仓库放在同级目录下（或通过环境变量覆盖路径）：

```text
workspace/
├── openharmony-ability-go/   # 本仓库
├── openharmony-ability-c/    # Ability C 运行时与原生插件
└── openharmony-ability/      # 匹配版本的 ArkTS 宿主与插件 HAR 源码
```

在本仓库根目录执行：

```bash
export OHOS_GO_ROOT=/path/to/go-patch/go

# 1. 编译 Go c-archive 并链接 examples/hap/entry/libs/arm64-v8a/libentry.so
python3 scripts/build-native.py --example mygo --arch arm64

# 2. 打包 HAP 并安装启动到显式指定的 hdc 设备
#    （模拟器直接使用 unsigned HAP；真机配置本地签名后追加 --signed）
ABILITY_ARKTS_ROOT=/path/to/openharmony-ability \
  python3 scripts/build-hap.py --target 127.0.0.1:5555

# 3. 模拟器生命周期、缩放与渲染验证
python3 scripts/verify-emulator.py --target 127.0.0.1:5555 \
  --restart --resize --background --name mygo-demo
```

真机运行需先在本地 `examples/hap/build-profile.json5` 配置签名并在 `scripts/build-hap.py` 中传入
`--signed`。**切勿提交签名凭证或生成的 `BuildProfile.ets`、`build/`、`evidence/` 产物。**

## 接入 Go 应用

在 OpenHarmony 上 Go 以 N-API 动态库加载，宿主不会调用 `func main()`，业务入口直接写在 `func init()` 中完成注册（完整从 0 接入指南见 [docs/getting-started.md](docs/getting-started.md)）：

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

一行命令直接从 Go module cache 编译链接 `libentry.so`（无需手动 clone 底层仓库）：

```bash
"$OHOS_GO_ROOT/bin/go" run github.com/harmony-contrib/openharmony-ability-go/cmd/ability-go build \
  -arch arm64 \
  -o ../hap/entry/libs/arm64-v8a/libentry.so \
  .
```

- **MyGo：**使用 `-tags mygo_host` 构建（通过 `github.com/egoist/mygo/host.Use` 注册，详见 [adapters/mygo/README.md](adapters/mygo/README.md)）。
- **Viva：**导入 `adapters/viva` 并使用 `-tags viva_host` 构建（通过 `github.com/vivaui/viva/host.Use` 注册，详见 [adapters/viva/README.md](adapters/viva/README.md)）。
- 宿主模式下 `App.Run` / `ui.Run` / `RunCanvas` 完成注册后即返回，应用生命周期由 Ability 宿主接管直至退出。

## 构建选项与环境变量

| 选项 / 环境变量 | 默认值 | 说明 |
| --- | --- | --- |
| `--example`（`build-native.py`） | `mygo` | 构建目标（`mygo`、`viva` 或下方原仓库 `-overlay` 示例） |
| `--arch`（`build-native.py`） | `arm64` | 目标架构：`arm64`（`arm64-v8a`）或 `amd64`（`x86_64`） |
| `--target`（`build-hap.py`） | 无 | 显式 `hdc` 设备序列号或地址，用于安装与启动 |
| `--signed`（`build-hap.py`） | 关闭 | 真机模式：校验并安装 `entry-default-signed.hap` |
| `OHOS_GO_ROOT` | 必填 | 包含 `BUILD-INFO.json` 的打包 `go-patch` 工具链根目录 |
| `DEVECO_STUDIO_HOME` / `OHOS_NDK_HOME` | DevEco 默认路径 | DevEco Studio `Contents` 目录或 OpenHarmony native SDK 路径 |
| `ABILITY_C_ROOT` | `../openharmony-ability-c` | `openharmony-ability-c` 路径 |
| `ABILITY_ARKTS_ROOT` | `../openharmony-ability` | ArkTS `native_ability` 与 `plugins/` HAR 源码路径 |
| `MYGO_ROOT` / `VIVA_ROOT` | 自动发现 | 可选覆盖 MyGo / Viva 仓库路径 |

## 示例与验证

| 示例 | 来源 | 用途 | native 构建 |
| --- | --- | --- | --- |
| `mygo` | [examples/mygo](examples/mygo/main.go) | 仓库内独立 MyGo 原生 UI 与视频示例 | `scripts/build-native.py --example mygo` |
| `viva` | [examples/viva](examples/viva/main.go) | 仓库内独立 Viva 原生 UI 与剪贴板示例 | `scripts/build-native.py --example viva` |
| `mygo-counter`、`mygo-gallery`、`mygo-text-input`、`mygo-tabs`、`mygo-embed-webview`、`mygo-music` | 原 MyGo 仓库（`-overlay`） | 不改业务源码直接构建原仓库示例（移动导航 Tab、内嵌 WebView、组件库、音频） | `scripts/build-native.py --example mygo-tabs` |
| `viva-hello`、`viva-textfield`、`viva-input`、`viva-webview` | 原 Viva 仓库（`-overlay`） | 不改业务源码直接构建原仓库指南示例 | `scripts/build-native.py --example viva-webview` |

无需连接设备即可在开发机运行完整 Go 与 C 单元测试：

```bash
go test -race ./... && go vet ./...
(cd adapters/mygo && go test -race -tags mygo_host ./... && go vet -tags mygo_host ./...)
(cd adapters/viva && go test -race -tags viva_host ./... && go vet -tags viva_host ./...)
bash scripts/test-gles-color.sh
clang -std=c11 -Wall -Wextra -Werror -fsanitize=address,undefined \
  -I internal/driver/cgo -I ../openharmony-ability-c/ability/include \
  tests/touch_dispatch.c -lm -o /tmp/test_touch_dispatch && /tmp/test_touch_dispatch
```

已完成 macOS 下 `arm64-v8a` 与 `x86_64` 原生构建，并在 HarmonyOS 真机（`ALN-AL00`，`arm64-v8a`，API 26）与模拟器验证了渲染、生命周期、多指触控、双指捏合缩放/旋转、惯性滚动与长按上下文菜单。部分系统服务（如麦克风采集、生物认证）依赖具体设备能力与权限声明（`ohos.permission.MICROPHONE`、`ohos.permission.ACCESS_BIOMETRIC`）。

## 文档

| 主题 | 文档 |
| --- | --- |
| 从 0 开始环境搭建、新建独立项目与依赖排错 | [docs/getting-started.md](docs/getting-started.md) |
| 两层架构与 Ability C 插件复用 | [docs/architecture.md](docs/architecture.md) |
| 源码布局、环境配置、单测与 HAP 打包 | [docs/development.md](docs/development.md) |
| 工具链与关联仓库版本锁定 | [docs/source-pins.json](docs/source-pins.json) |
| MyGo OHOS 适配器说明 | [adapters/mygo/README.md](adapters/mygo/README.md) |
| Viva OHOS 适配器说明 | [adapters/viva/README.md](adapters/viva/README.md) |

## 许可证

本项目自有代码采用 [Apache License 2.0](LICENSE) 许可，详见 [NOTICE](NOTICE)。第三方代码、移植着色器与 DevEco 模板材料保留其各自许可条款，见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) 与 `licenses/`。

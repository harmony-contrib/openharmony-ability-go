# OpenHarmony Ability Go

通过 `openharmony-ability-c` 将原生 Go UI 接入 OHOS UIAbility / XComponent。
Viva 和 MyGo 使用各自的通用自定义后端契约，OHOS 实现留在本库；业务继续使用原来的控件和应用 API。
模拟器走 EGL / GLES 3。验证范围和未完成项见 [validation.md](docs/validation.md)。

## 两层结构

| 层 | 目录 | 职责 |
| --- | --- | --- |
| 通用 Ability 接入 | `internal/host`、`internal/services` | 串行任务、生命周期、输入、Surface 世代、按需帧及类型化系统服务 |
| 原生实现 | `internal/driver/cgo`、`internal/gpu`、`internal/typography` | Ability C、EGL 租约、proc resolver、系统字体和 UTF-16 IME |
| 框架适配 | `adapters/viva`、`adapters/mygo` | 各自独立 Go module，使用框架公开后端、文本和 GPU 扩展 |

业务仅调用适配器的 `Register`。原生句柄、N-API、GLES 租约和 Ability C 桥路由均封装在内部。
通用层不依赖 UI 框架；MyGo 核心继续满足 `CGO_ENABLED=0`。公开的框架扩展也可用于其他操作系统。
窗口、文件、URL、通知等实现复用 Ability C 插件，具体映射见 [plugin-reuse.md](docs/plugin-reuse.md)。

Viva 消费原 `app.RunCanvas` / `RunApplication` 的正式 painter 帧，在适配器中绘制 GLES 几何和缓存文字/图片纹理。
MyGo 通过可选的 renderer factory 继续使用原 GL renderer、scene、布局和 glyph atlas；不向 `SurfaceNative` 增加平台字段。
原生字体生成字形/文字纹理，不做全窗口 CPU 图像渲染。

## 应用装配

在原 `package main` 增加一个平台装配文件；原 `main`、控件和业务逻辑可继续使用：

```go
//go:build openharmony && cgo

package main

import ohos "github.com/harmony-contrib/openharmony-ability-go/adapters/viva"

func init() {
    ohos.Register("myapp", func() error {
        main()
        return nil
    })
}
```

MyGo 改为导入 `adapters/mygo`，使用相同的注册方式。应用自己的构建装配使用匹配的通用自定义后端标签。
无需业务调用 `UseBackend` / `host.Use`、安装字体 provider 或操作 native surface。

宿主模式下 `RunCanvas` / `App.Run` 注册应用后返回，Ability 持有应用直至关闭。
依赖阻塞式 `Run` 返回后立即退出、或用 `defer` 清理运行中资源的业务需调整其入口生命周期。
MyGo 的 App 和字体系统为进程单例；退出后重新运行需要重启应用进程。

## 本地依赖

```text
project/
  southorange/
    openharmony-ability-go/
    viva/                         # 通用自定义后端扩展
    mygo/                         # 通用自定义后端、可选字体/渲染扩展
  ohos-rs/
    openharmony-ability-c/         # 生命周期、IME、原生剪贴板插件扩展
    openharmony-activity/          # NativeAbility 及配套 ArkTS 插件
```

源码版本见 [source-pins.json](docs/source-pins.json)，按 [源码准备说明](docs/development.md) 克隆并锁定各仓库。
框架扩展已保存在 richerfu 的 fork，尚未作为框架上游发布版本提供。
各 Go module 中的相对 `replace` 用于这套源码布局，`v0.0.0` 不是已发布的模块版本。
仅更换 Go 工具链不能补齐框架的后端边界。
必须使用 [go-patch](https://github.com/openharmony-command-package/go-patch) 的打包工具链，包含 `BUILD-INFO.json` 和 `ohos-scripts/cc-arm64`。
本地验证：Go 1.27.3、`GOOS=openharmony GOARCH=arm64`、DevEco 26.0.0.821 / API 26。
此 Go port 也满足 Linux build tag；通过通用标签 `viva_custom_backend` / `mygo_host` 排除内置桌面后端。
框架核心不包含 OHOS 平台实现或 `openharmony` 选择分支。

## 构建与验证

先以 DevEco **UI 模式**启动模拟器。当前工程使用 `workspace:*` 的本地插件依赖，首次执行：

```sh
ohpm-rs install --prefix examples/hap
export OHOS_GO_ROOT=/path/to/packaged/go-patch/go
python3 scripts/build-native.py --example integration
python3 scripts/build-hap.py --target 127.0.0.1:5555
python3 scripts/verify-emulator.py --target 127.0.0.1:5555 --framework viva --restart --select --resize --background --recreate --name viva
python3 scripts/verify-input.py --target 127.0.0.1:5555 --framework viva --field .15 .32 --expect-model --backspace --name viva-ime
python3 scripts/verify-clipboard.py --target 127.0.0.1:5555 --framework viva --field .15 .32 --name viva-clipboard
```

模拟器安装 unsigned HAP，无需签名。脚本先停止应用，再安装并启动，始终使用明确的 `--target`。
输入脚本使用系统中文和 emoji 候选；剪贴板脚本通过真实 Ctrl+C / Ctrl+X / Ctrl+V，验证框架模型的变化。
坐标参数是实际 XComponent 的比例，若修改示例布局需相应调整。

| `--example` | 内容 |
| --- | --- |
| `ability` | 普通 Viva 控件构成的 Ability 示例，仅使用公开适配器 |
| `integration` | Viva flex / MyGo ui 按钮和文本框、原生字体与插件探针 |
| `mygo-counter`、`mygo-gallery`、`mygo-text-input` | MyGo 原仓库示例 |
| `viva-hello`、`viva-textfield`、`viva-input` | Viva 原仓库示例 |

原仓库示例通过 Go overlay 增加装配文件，不修改业务源码。
当前构建脚本包含 `ability_go_validate` 探针，仅用于验证；业务打包可移除此标签。
每次构建记录源树摘要、工具链身份及 native / HAP SHA-256；运行证据保存在 `evidence/local/`。
宿主和适配器的本地检查命令见 [开发说明](docs/development.md#本地检查)。

完整设计见 [terminal-design.md](docs/terminal-design.md)。当前仍有多窗口、WebView、拖放、无障碍、部分系统服务及 Vulkan / 真机验证缺口，不能据此宣称所有功能完成。

项目代码采用 Apache-2.0，第三方条款见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。

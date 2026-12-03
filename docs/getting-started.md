# 从 0 开始接入 OpenHarmony Go 应用

本指南面向业务应用开发，介绍如何新建一个独立的 Go + ArkTS（DevEco Studio）工程并打包运行到 OpenHarmony 模拟器或 HarmonyOS 真机。

## 1. 环境准备

1. **DevEco Studio（API 26 Native SDK）**
   安装 DevEco Studio 并确认内置 OpenHarmony Native SDK（含 CMake、Ninja、Clang、`hdc`）可用：

   ```bash
   export DEVECO_STUDIO_HOME="/Applications/DevEco-Studio.app/Contents"
   export OHOS_NDK_HOME="$DEVECO_STUDIO_HOME/sdk/default/openharmony/native"
   export PATH="$DEVECO_STUDIO_HOME/sdk/default/openharmony/toolchains:$PATH"
   ```

2. **`go-patch` 工具链（`go1.27.3`）**
   下载并解压打包好的 [go-patch](https://github.com/openharmony-command-package/go-patch) 工具链（目录内需包含 `BUILD-INFO.json`、`bin/go`、`ohos-scripts/cc-arm64`）：

   ```bash
   export OHOS_GO_ROOT="/path/to/go1.27.3-ohos/go"
   export GOTOOLCHAIN=local

   "$OHOS_GO_ROOT/bin/go" version
   ```

---

## 2. 创建 Go 工程并编写 `func init()` 入口

在 OpenHarmony 上，Go 代码以 N-API 动态库（`libentry.so`）形式由 `NativeAbility` 加载，**宿主不会调用 `func main()`**；Go 运行时在模块加载时自动执行 `func init()` 完成适配器与业务入口注册，因此业务入口直接写在 `func init()` 中，`func main() {}` 留空即可。

> **为什么 `go.mod` 需要一条远程 `replace`？**
> Go 会忽略依赖模块自身的 `replace` 指令。在上游 `github.com/vivaui/viva` 与 `github.com/egoist/mygo`（[PR #2675](https://github.com/egoist/mygo/pull/2675)）正式合入 `viva_host` / `mygo_host` 通用宿主契约前，业务主模块的 `go.mod` 需保留对应 fork 的远程版本替换（最新版本见 [source-pins.json](source-pins.json)）。

### 方案 A：接入 Viva

```bash
mkdir -p my-ohos-app/go && cd my-ohos-app/go
```

创建 `go.mod`：

```go
module example.com/my-ohos-app

go 1.27.3

replace github.com/vivaui/viva => github.com/richerfu/viva v0.0.0-20261202094211-2ddac621837e
```

创建 `main.go`：

```go
//go:build openharmony && cgo

package main

import (
	"fmt"

	viva "github.com/harmony-contrib/openharmony-ability-go/adapters/viva"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func init() {
	clicks := 0

	// 默认启用 texture-backed XComponent 以支持内嵌 WebView 透明打洞合成；
	// 纯原生无 WebView 应用可追加 viva.WithSurfaceTexture(false) 保持直出 SURFACE。
	viva.Register("viva", func() error {
		page := func(c ui.C) {
			ui.Column(c).Fill().Pad(24).Gap(16).Children(func() {
				ui.Text(c, "Hello Viva on OpenHarmony").FontSize(24)
				if ui.Button(c, fmt.Sprintf("点击 +1 (%d)", clicks)).Width(220).Clicked() {
					clicks++
				}
			})
		}
		return ui.Run(
			app.Config{Title: "My Viva App", Width: 640, Height: 480},
			ui.PageConfig{View: page},
		)
	})
}

func main() {}
```

安装依赖并生成 `go.sum`：

```bash
"$OHOS_GO_ROOT/bin/go" get \
  github.com/harmony-contrib/openharmony-ability-go@main \
  github.com/harmony-contrib/openharmony-ability-go/adapters/viva@main
"$OHOS_GO_ROOT/bin/go" mod tidy
```

### 方案 B：接入 MyGo

```bash
mkdir -p my-ohos-app/go && cd my-ohos-app/go
```

创建 `go.mod`：

```go
module example.com/my-ohos-app

go 1.27.3

replace github.com/egoist/mygo => github.com/richerfu/mygo v0.0.0-20261202090337-854a990811b6
```

创建 `main.go`：

```go
//go:build openharmony && cgo

package main

import (
	myapp "github.com/egoist/mygo"
	myui "github.com/egoist/mygo/ui"
	mygo "github.com/harmony-contrib/openharmony-ability-go/adapters/mygo"
)

func init() {
	clicks := 0

	// 默认启用 texture-backed XComponent 以支持内嵌 WebView 透明打洞合成；
	// 纯原生无 WebView 应用可追加 mygo.WithSurfaceTexture(false) 保持直出 SURFACE。
	mygo.Register("mygo", func() error {
		content := myui.View(func(c *myui.Context) {
			myui.Column(c).Fill().Center().Gap(16).Children(func() {
				myui.Text(c, "Hello MyGo on OpenHarmony").FontSize(24)
				if myui.PrimaryButton(c.Key("inc"), "点击 +1").Width(160).Height(52).Clicked() {
					clicks++
				}
				myui.Textf(c, "Clicks: %d", clicks).FontSize(22)
			})
		})
		myapp.App.WhenReady(func() {
			myapp.NewWindow(myapp.WindowOptions{
				Title:   "My MyGo App",
				Width:   640,
				Height:  480,
				Content: content,
			})
		})
		return myapp.App.Run()
	})
}

func main() {}
```

安装依赖并生成 `go.sum`：

```bash
"$OHOS_GO_ROOT/bin/go" get \
  github.com/harmony-contrib/openharmony-ability-go@main \
  github.com/harmony-contrib/openharmony-ability-go/adapters/mygo@main
"$OHOS_GO_ROOT/bin/go" mod tidy
```

---

## 3. 一键编译 `libentry.so`

在 `my-ohos-app/go` 目录下执行：

```bash
# 真机 / ARM64 模拟器（arm64-v8a）
"$OHOS_GO_ROOT/bin/go" run github.com/harmony-contrib/openharmony-ability-go/cmd/ability-go build \
  -arch arm64 \
  -o ../hap/entry/libs/arm64-v8a/libentry.so \
  .

# x86_64 模拟器把 -arch 改为 amd64 即可：
# "$OHOS_GO_ROOT/bin/go" run github.com/harmony-contrib/openharmony-ability-go/cmd/ability-go build \
#   -arch amd64 \
#   -o ../hap/entry/libs/x86_64/libentry.so \
#   .
```

---

## 4. 在 DevEco Studio 工程中接入 ArkTS 宿主

使用 DevEco Studio 新建一个标准的 **Empty Ability**（Stage 模型，API 20+）工程存放到 `my-ohos-app/hap`，然后按以下四步接入：

### 4.1 添加 OHPM 依赖（`hap/entry/oh-package.json5`）

引入 `@ohos-rs/ability`、所需插件（按业务用到的能力增减）以及 `libentry.so` 类型声明：

```json5
{
  "name": "entry",
  "version": "1.0.0",
  "dependencies": {
    "libentry.so": "file:./src/main/cpp/types/libentry",
    "@ohos-rs/ability": "1.0.0-beta.8",
    "@ohos-rs/ability-plugin-window": "1.0.0-beta.8",
    "@ohos-rs/ability-plugin-webview": "1.0.0-beta.8",
    "@ohos-rs/ability-plugin-navigation": "1.0.0-beta.7",
    "@ohos-rs/ability-plugin-menu": "1.0.0-beta.8",
    "@ohos-rs/ability-plugin-files": "1.0.0-beta.8",
    "@ohos-rs/ability-plugin-url": "1.0.0-beta.8",
    "@ohos-rs/ability-plugin-notification": "1.0.0-beta.8",
    "@ohos-rs/ability-plugin-system-state": "1.0.0-beta.8",
    "@ohos-rs/ability-plugin-app-control": "1.0.0-beta.8",
    "@ohos-rs/ability-plugin-accessibility": "1.0.0-beta.8",
    "@ohos-rs/ability-plugin-autostart": "1.0.0-beta.8",
    "@ohos-rs/ability-plugin-deep-link": "1.0.0-beta.8",
    "@ohos-rs/ability-plugin-global-shortcut": "1.0.0-beta.8",
    "@ohos-rs/ability-plugin-statusbar": "1.0.0-beta.8",
    "@ohos-rs/ability-plugin-permission": "1.0.0-beta.8",
    "@ohos-rs/ability-plugin-process": "1.0.0-beta.8"
  }
}
```

> **版本注意：** `@ohos-rs/ability` 在 OHPM 的 `latest` 标签仍指向 `0.3.0`，请显式填写 `1.0.0-beta.8`（含 underlay WebView 打洞与 `NavigationSlot` 扩展点）以及配套的 `@ohos-rs/ability-plugin-navigation: "1.0.0-beta.7"`，然后在工程目录执行 `ohpm install` 或在 DevEco Studio 中点击 **Sync Now**。

### 4.2 添加 `libentry.so` 类型声明

创建 `hap/entry/src/main/cpp/types/libentry/oh-package.json5`：

```json5
{
  "name": "libentry.so",
  "version": "0.1.0",
  "types": "./index.d.ts"
}
```

创建 `hap/entry/src/main/cpp/types/libentry/index.d.ts`：

```ts
export const setExitHandler: (handler: () => void) => void;

export const setSurfaceOrigin: (x: number, y: number) => void;
```

### 4.3 配置 `EntryAbility.ets`

修改 `hap/entry/src/main/ets/entryability/EntryAbility.ets`，继承 `NativeAbility` 并按需注册桥接插件（`moduleName` 与 `libentry.so` 的模块名 `"entry"` 保持一致）：

```ts
import { NativeAbility, LazyPlugin } from "@ohos-rs/ability";
import { WindowPlugin } from "@ohos-rs/ability-plugin-window";
import { WebviewPlugin } from "@ohos-rs/ability-plugin-webview";
import { NavigationPlugin } from "@ohos-rs/ability-plugin-navigation";
import { MenuPlugin } from "@ohos-rs/ability-plugin-menu";
import { FilesPlugin } from "@ohos-rs/ability-plugin-files";
import { UrlPlugin } from "@ohos-rs/ability-plugin-url";
import { NotificationPlugin } from "@ohos-rs/ability-plugin-notification";
import { SystemStatePlugin } from "@ohos-rs/ability-plugin-system-state";
import { AppControlPlugin } from "@ohos-rs/ability-plugin-app-control";
import { AccessibilityPlugin } from "@ohos-rs/ability-plugin-accessibility";
import { AutostartPlugin } from "@ohos-rs/ability-plugin-autostart";
import { DeepLinkPlugin } from "@ohos-rs/ability-plugin-deep-link";
import { GlobalShortcutPlugin } from "@ohos-rs/ability-plugin-global-shortcut";
import { StatusbarPlugin } from "@ohos-rs/ability-plugin-statusbar";
import { PermissionPlugin } from "@ohos-rs/ability-plugin-permission";
import { ProcessPlugin } from "@ohos-rs/ability-plugin-process";
import { window } from "@kit.ArkUI";
import { BusinessError } from "@kit.BasicServicesKit";
import { hilog } from "@kit.PerformanceAnalysisKit";
import native from "libentry.so";

export default class EntryAbility extends NativeAbility {
  public bridgePlugins = [
    new LazyPlugin(() => new WindowPlugin()),
    new LazyPlugin(() => new WebviewPlugin()),
    new LazyPlugin(() => new NavigationPlugin()),
    new LazyPlugin(() => new MenuPlugin()),
    new LazyPlugin(() => new FilesPlugin()),
    new LazyPlugin(() => new UrlPlugin()),
    new LazyPlugin(() => new NotificationPlugin({ scheme: "myapp" })),
    new LazyPlugin(() => new SystemStatePlugin()),
    new LazyPlugin(() => new AppControlPlugin()),
    new LazyPlugin(() => new AccessibilityPlugin()),
    new LazyPlugin(() => new AutostartPlugin()),
    new LazyPlugin(() => new DeepLinkPlugin()),
    new LazyPlugin(() => new GlobalShortcutPlugin()),
    new LazyPlugin(() => new StatusbarPlugin()),
    new LazyPlugin(() => new PermissionPlugin()),
    new LazyPlugin(() => new ProcessPlugin()),
  ];
  public moduleName: string = "entry";
  public defaultPage: boolean = false;

  protected override async loadWindowStageContent(stage: window.WindowStage): Promise<void> {
    native.setExitHandler(() => {
      this.context.terminateSelf().catch((error: BusinessError) => {
        hilog.error(0, "AbilityGoHost", "terminateSelf failed: %{public}s", error.message);
      });
    });
    await stage.loadContent("pages/Index");
  }
}
```

### 4.4 配置 `Index.ets`

修改 `hap/entry/src/main/ets/pages/Index.ets`，挂载 `DefaultXComponent` 并接好系统返回拦截与屏幕原点上报（IME 光标定位依赖）：

```ts
import { DefaultXComponent, invokeNativeBackPressInterceptor } from "@ohos-rs/ability";
import { MenuBarComponent } from "@ohos-rs/ability-plugin-menu";
import {
  handleNavigationBackPress,
  NavigationBottomTabBarComponent,
  NavigationTopBarComponent,
} from "@ohos-rs/ability-plugin-navigation";
import native from "libentry.so";

@Entry
@Component
struct Index {
  onBackPress(): boolean {
    if (handleNavigationBackPress(this.getUIContext(), 0)) {
      return true;
    }
    return invokeNativeBackPressInterceptor("entry");
  }

  private updateSurfaceOrigin(): void {
    const rect = this.getUIContext().getComponentUtils().getRectangleById("native-surface");
    native.setSurfaceOrigin(rect.screenOffset.x, rect.screenOffset.y);
  }

  build() {
    Column() {
      MenuBarComponent({ windowId: 0 })
      NavigationTopBarComponent({ windowId: 0 })
      DefaultXComponent({ moduleName: "entry" })
        .id("native-surface")
        .onAreaChange(() => this.updateSurfaceOrigin())
        .width("100%")
        .layoutWeight(1)
      NavigationBottomTabBarComponent({ windowId: 0 })
    }
    .width("100%")
    .height("100%")
  }
}
```

### 4.5 按需声明权限（`hap/entry/src/main/module.json5`）

仅声明业务实际用到的权限（例如网络/WebView 需 `ohos.permission.INTERNET`、`ohos.permission.GET_NETWORK_INFO`；麦克风需 `ohos.permission.MICROPHONE`；生物认证需 `ohos.permission.ACCESS_BIOMETRIC`）。

> **注意：** 不要无故声明受限 ACL 权限（如 `ohos.permission.READ_PASTEBOARD`），否则普通真机调试证书在安装时会报 `code:9568289`。

---

## 5. 运行与调试

- **DevEco Studio**：直接选择模拟器或已连接真机点击 **Run**（真机首次运行请在 **File → Project Structure → Signing Configs** 勾选 **Automatically generate signature**）。
- **命令行查看日志**：

```bash
hdc list targets
hdc -t <device-id> shell "hilog -x | grep -E 'AbilityGo|WebviewSurface|OHAbility' | tail -n 80"
```

---

## 6. 常见问题排查

| 现象 / 报错 | 原因 | 解决方法 |
| --- | --- | --- |
| `module github.com/egoist/mygo@latest found, but does not contain package .../host` | 主模块 `go.mod` 漏写了 fork `replace`（Go 不会继承依赖中的 `replace`） | 按第 2 节在主模块 `go.mod` 中添加对应远程 `replace` |
| `GOPROXY` 拉取最新提交 404 或超时 | 代理镜像尚未同步最新提交 | 临时加 `GOPROXY=direct` 执行 `go get` / `go mod tidy` |
| `packaged go-patch toolchain not found (missing BUILD-INFO.json)` | `OHOS_GO_ROOT` 指向了系统标准 Go 而非 `go-patch` 包 | 设置 `OHOS_GO_ROOT` 指向含 `BUILD-INFO.json` 的 `go-patch` 工具链目录 |
| `OpenHarmony native SDK not found` | 未检测到 DevEco Studio Native SDK | 设置 `OHOS_NDK_HOME` 或 `DEVECO_STUDIO_HOME`，或在 `ability-go build` 中传 `-ndk` |
| 应用启动后黑屏或无界面 | 业务代码写在了 `func main()` 中未在 `func init()` 注册 | 将 `mygo.Register(...)` / `viva.Register(...)` 移入 `func init()` |
| 真机安装报错 `code:9568289 ... READ_PASTEBOARD` | 调试证书未包含受限剪贴板 ACL 权限 | 从 `module.json5` 的 `requestPermissions` 移除该项后重新编译 |

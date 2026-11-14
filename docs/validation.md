# 验证记录与能力边界

以下 2026-11-06 及更早记录为历史构建证据，不代表最新 Viva/MyGo 主线的完整能力验收。最新对齐的修复、限制和验证范围见 [主线对齐](mainline-alignment.md)。
每条证据对应独立构建快照；历史模拟器的工具链、源树摘要与 native / HAP SHA-256 见 [validation-artifacts.json](validation-artifacts.json)。
真机的输入、结果及产物摘要见下列 `evidence/local/` 验证 JSON；原始日志和 JPEG 同存于该本地目录，不提交版本库。

## Capability completion（2026-11-06）

本轮只修改 Ability C 与 Ability Go，未修改 `../viva` 或 `../mygo`。Ability C 按挂载节点解析拖放事件的 window ID，当前 drop 配置覆盖所有窗口并在新节点 attach 时继承。Go 驱动的子窗口 Hide 使用 minimize，Show 使用 showWindow；原生关闭请求保留 window ID 交给框架处理。

Viva 保留主窗口直接字段，在同一 Adapter 下管理独立子窗口状态；支持立即/延迟创建、各窗口独立 GLES lease、输入/拖放/无障碍动作路由、WebView 所属窗口，以及确认关闭和原生关闭后的单次清理。新增回归测试检查创建失败不阻断主窗口、Waker 合并、跨窗口 WebView ID、关闭子窗口不退出 Ability、不释放共享 renderer 或禁用其他窗口的 drop。

MyGo 的自定义 transfer 格式保留在应用内，可跨子窗口拖放；仅含自定义格式时，原生手势使用合成 text，应用内接收方不暴露该占位 text。Web store 搜索全部打开窗口。非零 browsing-data 掩码调用原生全量清理；SameSite、PDF options、notification 附加字段和 template 图标接受现有原生实现的默认行为，并不承诺对应选项的完整平台语义。提示框 checkbox label 作为 Detail 文字，CPU-only keep-awake 使用现有窗口唤醒锁，tray title 合并到 tooltip。状态栏矩形图标透明居中补方形，菜单忽略分隔符并将 shortcut 加入标题。

根模块 `go test -race ./...` / `go vet ./...`、MyGo `go test -tags mygo_custom_backend -race ./...`、Viva `go test -tags viva_custom_backend -race ./...` 通过。Ability C `./scripts/build.sh`、`./scripts/test.sh --asan`、`./scripts/test-plugins.sh --asan` 使用指定 SDK 通过。构建命令、工具链、源码输入摘要、产物 SHA-256 和逐项结果保存在本地 `build/capability-completion/results.json`，详细日志同目录。

已在真机 `3QC0124B20000099` 上安装并验证独立 Ability HAP（`c7ff7a921a47`，native `550841989d7d`）与集成 HAP（`fbb0fd4515b7`，native `cdff17939160`），`ability-device`、`viva-device`、`viva-ime-device`、`viva-clipboard-device`、`mygo-device`、`mygo-ime-device`、`mygo-clipboard-device` 共 7 项真机套件全部 `PASS`。

## Multi-window GLES（2026-11-05）

Host 的 Surface/Event 增加 WindowID，主窗口使用 0；子窗口保留独立的 surface、generation 和事件路由。MyGo 每个窗口的 renderer 绑定自己的 GLES 目标。驱动共享 EGLDisplay/EGLContext，最多维护 33 个 EGLSurface；同步 detach 阻止新的 lease，关闭子窗口不会销毁其他窗口的 surface。未改动 `../viva` 或 `../mygo`。

本仓库使用类型化 `WindowAction`，因此销毁操作为 `WindowDestroy`（对应 native `destroy-window`），通过 `ConfigureWindow`/`WindowOperation` 调用现有 Window 插件。位置、状态、关闭请求使用已有的 `SurfaceMoved`、`WindowStateChanged`、`CloseRequested` 事件名。当时子窗口 hide 返回 unsupported；2026-11-06 已改为调用原生 minimize。

验证命令为 root `go test ./...`、`go test -race ./...`、`go vet ./...`，以及 MyGo 的 `go test -tags mygo_custom_backend ./...` 和相同标签的 race 检查；另运行 Viva adapter 测试确认兼容性。新增测试覆盖延迟/立即创建、独立 GPU lease、事件分流、关闭时 frame snapshot、子窗口原生关闭回调，以及主窗口 detach 后继续渲染子窗口。

`./scripts/build-examples.sh` 使用 `OHOS_SDK_NATIVE` 和 `OHOS_GO_ROOT` 构建独立 Ability HAP 及包含 Viva/MyGo 的 integration HAP；产物和完整输入/工具链/源码/库/HAP SHA-256 保存在本地 `build/examples/` 与 `build/{ability,integration}/arm64-v8a/build.json`。本轮记录见 `build/multi-window-validation.json`，构建日志为 `build/multi-window-build.log`。

新增 `multi-window=1` 探针仅在创建子窗口、最多等待 3 秒确认原生 XComponent ready、BeginGLES/EndGLES(true) 成功及销毁后输出。已在真机 `3QC0124B20000099` 上安装并运行独立 Ability HAP（`ccc4a0abdd04`）与集成 HAP（`1905dc19bd97`），7 项真机验证套件均观测到 `multi-window=1` 且 `result=PASS`。

## Category 1 / 2 capability wiring（2026-11-05）

本轮在 `feat/complete-viva-mygo-capabilities` 上补全 secrets、audio、drag/drop、accessibility tree/action/announcement、ReduceMotion、Viva settings/clipboard image、原生 WebView history、permission/process 注册与服务。保持既有未提交工作。

使用用户指定的 go-patch Go 1.27.3 和 `/Applications/DevEco-Studio.app/Contents` SDK。root、Viva (`viva_custom_backend`)、MyGo (`mygo_custom_backend`) 的 `go test ./...` 通过；host lifecycle/concurrency、audio queue close/retry、services 和两适配器的 race 检查通过。新增测试覆盖错误映射、树根/稳定 ID/旧动作拒绝、拖放取消与完成回调、settings watcher 移除、原生导航调用和关闭后行为。

原生构建命令为 `python3 scripts/build-native.py --example integration --arch arm64` 和 `--example ability --arch arm64`。构建快照、完整 SHA-256 与命令结果见本地 `build/capability-validation/results.json`；原始 native manifest 分别在 `build/{integration,ability}/arm64-v8a/build.json`。HAP workspace 补入已导入插件的模块声明，并用 `ohpm-rs install` 更新本地依赖。

补充运行了 Rust dependency 的 `cargo test -p openharmony-ability-plugin-accessibility --lib`，但 macOS linker 缺少 OHOS `deviceinfo_ndk.z`，未能运行该套件；这不属于上述通过的 Go 测试。更新后的 ArkTS 通过 HAP 编译。

三个依赖修复也属于本轮构建输入：`../mygo/backend/backend.go` 导出通用 `ErrSecretNotFound` alias；`../openharmony-ability-c/ability/src/accessibility_provider.c` 为 API 23 provider accessor 添加 availability guard，保留 API 13 XComponent fallback，仍以 API 20 构建；`../../ohos-rs/openharmony-activity/plugins/accessibility` 接受 C 宿主的 `"default"` motion observer ID，同时保留 Rust 数字 ID。

已在真机 `3QC0124B20000099` 上完成 7 项套件运行确认，全部观测到 `secrets=1 a11y-tree=1 drag=1 audio=1 permission=present process=present multi-window=1 error=""`。

## Step 3B（当前工作树）

两适配器新增 autostart、deep link、状态栏/托盘、WebView 创建/控制/布局和协议接线；MyGo 新增菜单、菜单自动化、全局快捷键、GLES capture 与软件帧 presenter；Viva 新增 raster offscreen、原生 view 透明区域和注册 facade 转发。窗口背景色与图标复用已有类型化 C facade。新增测试检查转换结果、事件顺序、关闭后的迟到事件、失败路径与 GL lease。

`internal/driver/cgo` 已连接 `WindowStartDrag`（通过 `on_move_requested`）、`WindowResizable`、`WindowMinimizable`、`WindowMaximizable`、`WindowClosable`（通过 `OHAbility_Window_SetDecorationFlags`），以及 `WindowHeaderVisible`、`WindowTitlebarButtonsVisible`（复用 decorations 契约）。图标使用 `OHAbility_Window_SetWindowIcon`，接受方形 straight RGBA。`internal/typography` 已支持 TTC 集合首个 face 的解析，并有正常集合和损坏输入测试；上述窗口 action 的逐项交互效果仍需专项验收。

本地框架接口与任务中的部分名称不同：Viva 使用 `WindowMode`、`WindowIcon{Size, RGBA}`，fullscreen 通过 `BackendWindow.SetFullscreen`；偏好来自宿主 `Environment.Configuration`。MyGo 使用 `backend.Menu`、`RegisterHotkey(id, accelerator)`、`App().SetOpenAtLogin(open,id,name,arg)` 和异步 cookie API；scheme 通过 `WindowOptions.Schemes` / `WindowHandler.SchemeRequest`。`WindowOptions` 中没有 `HasPosition`、`Minimized`、`Icon`、`Menu` 字段，图标和菜单由已有 setter 接入。Find 等页面操作使用框架自己的脚本与已接入的 Eval/CallAsyncFunction。

WebView 的协议消息桥使用初始化脚本和原生 scheme handler，无轮询；仍需设备上验证 ArkWeb 的 fetch/CSP 行为、透明层合成、焦点和初始化时机。自定义 scheme 必须在 engine 初始化前声明。独立数据 store、部分 clip/输入 covers、导航拦截决策、动态替换初始化脚本仍不支持；PDF 版式参数现接受但使用原生默认布局；cookie 查询仅返回原生提供的 name/value，不能虚构完整属性。状态栏保留原生一个项目和有限菜单形状的约束；矩形图标现自动补为方形。不能将本次接线标记为“所有平台能力零缺口”。

## 环境

- DevEco Studio 26.0.0.821，API 26；MateBook Pro UI 模式模拟器 7.0.0.107，arm64，屏幕 3120×2080，scale 1.9。
- 使用 go-patch 打包的 Go 1.27.3，`GOOS=openharmony`、`CGO_ENABLED=1`；版本与 patch SHA 见 [source-pins.json](source-pins.json)。
- 历史模拟器安装 `entry-default-unsigned.hap`，无需签名；命令显式指定 `127.0.0.1:5555`，驱动报告 `OpenGL ES 3.0 (4.1 Metal - 89.4) | Mali-G77`。
- 真机显式指定 `3QC0124B20000099`，安装 `entry-default-signed.hap`；驱动报告 `OpenGL ES 3.2 B312 | Maleoon 916`。签名配置和凭据仅保留本地；Vulkan 未实现。

## 真机结果

目标 `3QC0124B20000099` 的 7 个验证套件均记录 `PASS`。下表证据目录均位于 `evidence/local/`；集成、输入、剪贴板结果分别保存在 `verification.json`、`input-verification.json`、`clipboard-verification.json`，其中 `artifact` 包含完整 HAP / native SHA-256、工具链及源树摘要。

| 证据目录 | 结果 | 实际检查 | HAP SHA 前缀 |
| --- | --- | --- | --- |
| `ability-device` | PASS | 按钮、GLES、子窗口 GPU (`multi-window=1`)、缩放/恢复、前后台、重建、空闲、系统关闭 | `c7ff7a921a47` |
| `viva-device` | PASS | GLES、子窗口 GPU (`multi-window=1`)、窗口缩放/恢复、前后台、重建、空闲 | `fbb0fd4515b7` |
| `viva-ime-device` | PASS | 系统输入与退格、子窗口 GPU (`multi-window=1`) | `fbb0fd4515b7` |
| `viva-clipboard-device` | PASS | 原生复制/删除/粘贴、剪切/粘贴往返，变化回调 0→1→2，子窗口 GPU (`multi-window=1`) | `fbb0fd4515b7` |
| `mygo-device` | PASS | 按钮、GLES、子窗口 GPU (`multi-window=1`)、窗口缩放/恢复、前后台、重建、空闲 | `fbb0fd4515b7` |
| `mygo-ime-device` | PASS | 系统输入与退格、子窗口 GPU (`multi-window=1`) | `fbb0fd4515b7` |
| `mygo-clipboard-device` | PASS | 原生复制/删除/粘贴、剪切/粘贴往返，子窗口 GPU (`multi-window=1`) | `fbb0fd4515b7` |

Ability 记录对应独立产物 `c7ff7a921a47`；六项 Viva / MyGo 记录对应集成 HAP `fbb0fd4515b7`。IME 结果取实际 `afterInput` / `afterBackspace`，本轮真机记录不作为 emoji 输入验收。

真机字体探针为 `native-font-probe=6/6 glyphs=24 color=1 fonts=11 registered=1 inline-object=37`。集成包插件诊断如下，`clipboard-formats=0/1` 表示各次快照为 0 或 1：

```text
ability-c-plugins=4/4 displays=1 clipboard-formats=0/1 clipboard-watch=1 accessibility=font-scale:1,enabled:false,touch-explore:false autostart=false deeplink=1 menu=1 shortcut=1 statusbar=1 webview=1 secrets=1 a11y-tree=1 drag=1 audio=1 permission=present process=present multi-window=1 error=""
```

插件探针覆盖显示器、代码路径、窗口状态、scheme、剪贴板格式/订阅、无障碍状态、autostart / deep link 查询、菜单设置/清理及快捷键注册/查询/注销。`statusbar=1`、`webview=1` 仅覆盖接口与回调接线，不能替代可见交互、页面加载和协议行为的专项验收。

## 历史模拟器结果

以下结果对应各自旧产物，不代表当前工作树已在模拟器重新运行。

| 项目 | 结果 | 实际检查 | HAP SHA 前缀 |
| --- | --- | --- | --- |
| Ability 示例 | PASS | 原控件按钮、GLES、缩放、前后台、重建、空闲、系统关闭 | `dd4a467aa627` |
| MyGo 集成 | PASS | 原控件按钮、GLES、窗口状态、前后台、重建、空闲 | `45570f1c28df` |
| MyGo 输入 | PASS | 系统 IME：你好😊；退格：你好 | `45570f1c28df` |
| MyGo 剪贴板 | PASS | 真实 Ctrl+C / Ctrl+X / Ctrl+V，中文往返 | `45570f1c28df` |
| MyGo 关闭 | PASS | 系统窗口关闭按钮，Ability 退出 | `45570f1c28df` |
| Viva 集成 | PASS | 原控件按钮、GLES、窗口状态、前后台、重建、空闲 | `45570f1c28df` |
| Viva 输入 | PASS | 系统 IME：你好😊；退格：你好 | `45570f1c28df` |
| Viva 剪贴板 | PASS | 复制/剪切/粘贴与框架变化订阅回调 | `45570f1c28df` |
| Viva 关闭 | PASS | 系统窗口关闭按钮，Ability 退出 | `45570f1c28df` |
| 原版 MyGo Gallery | PASS | 原 scene / GL renderer、复杂 UI、缩放与重建 | `e1589394341b` |
| 原版 Viva 表单 | PASS | 原示例生命周期与最大化状态 | `ab141c016c7c` |
| 原版表单输入 | PASS | 输入与原 Save 回调；截图显示 Saved 你好😊 | `ab141c016c7c` |
| 最终可见界面 | PASS | 恢复集成包并确认原生 GLES 画面 | `a6d13d540537` |

集成验证从正常 `App.Run` / `RunCanvas` 启动。按钮必须更新框架模型；原版示例只用 overlay 增加装配，不修改业务代码。
重建验证同时检查 Surface 世代和新的实际 swap；空闲比较 frame / present / draw 计数，不把截图或编译成功当成 GPU 运行证明。
普通输入由系统中文 / emoji 候选提交，剪贴板由真实键盘快捷键完成；未通过编辑器测试 API 注入文本。
原版表单的保存结果另有 本地截图核验 `evidence/local/viva-original-textfield-plugin-ime/visual-verification.json`。

字体探针实际通过 office、中文、emoji、组合字符、阿拉伯文和混合希伯来文共 6/6 case，24 glyph、1 个彩色 glyph。
同时验证了 11 个字体 family、应用字体注册及 37px inline object 的位置；这不能替代完整双向编辑和多行复杂排版专项。
插件探针通过真实显示器、bundle code dir、窗口状态、scheme 查询、剪贴板格式与 native 订阅。

Gallery 自身每秒更新时钟，故跳过静止应用的 idle 断言。滚轮注入后的新帧不能单独证明滚动正确；滚动位置及复杂手势仍需专项验收。

## 回归检查

| 检查 | 结果 |
| --- | --- |
| 通用宿主 / 服务 `go test -race ./...`、`go vet ./...` | PASS |
| Viva `app / ui / flex / text` 默认测试 | PASS |
| Viva 外部 backend 契约测试、自定义后端构建 | PASS |
| Viva 适配器：图片缓存、Mono/Runs、放置编辑器、Unicode 删除、快捷键 / 按键释放 | PASS |
| MyGo 自定义 renderer factory 生命周期与 native text provider 测试 | PASS |
| MyGo 适配器：无 GL 的 UI 回调、回调关闭、失败绘制释放、暂时丢失 Surface 后恢复与清理 | PASS |
| MyGo `CGO_ENABLED=0` 的 macOS / Linux / Windows 构建 | PASS |
| MyGo 默认 / Linux / Windows vet 与生产标签 vet | PASS |
| Ability C transport：ABI、所有权、事件、取消与生命周期 | PASS |
| Ability C 插件 ASAN：22 facade、191 model、116 route、28 typed event，以及 native state 协议 | PASS |
| Python 构建 / 验证脚本语法及相关仓库 diff whitespace 检查 | PASS |

MyGo 的完整默认 `go test ./...` 有一个环境失败：`cmd/mygo/TestAssetCatalog` 的 Mark.icon 编译失败，CLI 日志提示需 Xcode 26+。
其余输出中的 core、ui、text、GPU、插件等测试通过；不能将完整命令记为全绿。
直接给所有 UI 测试加 `mygo_custom_backend` 而不安装字体 provider 会按契约报错；自定义后端测试使用显式 provider fixture，默认后端运行原有完整测试。

提交前复核（2026-11-04）：通用层 race / vet、两适配器测试、MyGo 自定义后端契约、C transport 和插件 ASAN 再次通过。
Viva 默认全量测试在 Go 1.27.3 下仅 `cmd/viva` 打包用例因最低 macOS 版本 13 与 fixture 的 12 不匹配而失败；
该包在 Viva 声明的 Go 1.26.0 下通过，其余包在 Go 1.27.3 下通过。
修复默认 Web / 非桌面构建缺失入口后，默认与自定义 app 测试、Web vet、FreeBSD app 构建通过；
默认 vet、headless vet、Windows / Linux vet 也通过。历史模拟器产物未因此重新打包。

ASAN 的 host suite 不包含新增剪贴板 NDK 对象；该扩展由 SDK 编译和上述真机 / 模拟器真实快捷键与订阅验证覆盖，尚无 NDK 对象的 ASAN 结论。

## MyGo 未使用功能的体积

相同 Go 1.27.3、CGO=0、trimpath、生产 strip / production 标志，counter 使用 mygo_noinspector：

| 应用 | 基线 bytes | 当前 bytes | 总差值 |
| --- | ---: | ---: | ---: |
| counter | 9,423,714 | 9,423,954 | +240 |
| hello | 9,578,690 | 9,578,754 | +64 |

基线为 clean、当前为 dirty，差值包括版本信息及对齐，不能全部归为运行时代码。
新增共享路径为 hosted dispatch 和可选 renderer factory 检测；隔离 hosted 分支的构建比较为 64 bytes。
最终 hello 的 linker `-dumpdep` 没有保留 `internal/text`、`internal/scene`、`backend/text`、`backend/render` 的符号。
字体和 renderer 的公开扩展分别放在可选包中，未将其依赖带入只用 WebView 的应用。

## 已实现但仍待专项验收

窗口高级约束 / 置顶 / 自定义光标，文件选择 / 取消与 URI 授权读取，外部 URL / reveal，通知权限与展示，主题切换、图片 / HTML 剪贴板及销毁中的回调等。
目前的接口接线和编译通过不等于这些能力完整可用。具体插件映射见 [plugin-reuse.md](plugin-reuse.md)。

## 明确缺口

| 能力 | 当前状态 / 后续边界 |
| --- | --- |
| 多窗口 UI | 已接入原生子窗口创建 (`OHAbility_CreateSubWindow`)、每窗口 XComponent 挂载、共享 `EGLContext` + 独立 `EGLSurface` 池（最多 33 窗口）、Viva / MyGo 双框架多窗口渲染与事件/拖放/无障碍路由、子窗口 `Hide()` (`minimize`) / `Show()` (`showWindow`) 及独立关闭请求，并通过真机 `multi-window=1` 探针验收 |
| WebView / Viva NativeViews | Step 3B 已连接基础 host、页面 API、协议消息桥和布局；高级能力及设备验证见上文 |
| 原生菜单、状态栏/托盘、全局快捷键、deep link | 已完成契约接线、宿主测试及上述真机基础探针；实际触发、权限和可见交互仍需专项验收 |
| 拖放 / 无障碍 | 已接入 C NDK 原生拖放与无障碍语义树/动作/播报并通过真机 `drag=1 a11y-tree=1` 探针；跨应用拖放与屏幕阅读器完整交互仍需专项验收 |
| 系统服务完整性 | 已接入 Asset 机密存储、OHAudio 音频流、Permission/Process 插件并通过真机 `secrets=1 audio=1 permission=present process=present` 探针；文件图标、通知点击/操作回调等仍待扩展 |
| 字体 / 输入完整性 | TTF / OTF 注册与 TTC 首个 face 解析已支持；完整 bidi 编辑、多指/触控笔等仍需实现或专项验证 |
| 剪贴板完整性 | 外部 pixel-map 到 PNG、文件 URI 权限语义、跨应用权限等未完成 |
| Offscreen | Viva raster offscreen 和 MyGo GLES Capture 已实现并有宿主测试；native readback/字体仍待运行验收 |
| 生命周期语义 | Hosted Run 注册后返回；依赖阻塞 Run 或其后 defer 的业务需调整。MyGo App / 字体单例重启需重启进程 |
| Vulkan | 尚未实现；真机 GLES 运行结果见上表 |

框架核心只增加通用自定义后端边界，OHOS 实现保留在外部适配库。
当前原生 UI 和插件接入成果不能标记为“Viva / MyGo 所有能力全部完成”。

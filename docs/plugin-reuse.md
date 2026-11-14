# Ability C 插件复用

可以复用，并已把系统能力集中到 Ability C 插件。框架核心只看到通用后端契约，业务只连接各自适配器。

本页设备结果均为历史产物证据，不代表当前主线的新包已运行通过。最新源码和本轮验收状态见 [主线对齐](mainline-alignment.md)。

## 当前连接

| 能力 | Ability C 插件 | Go / 框架映射 | 验证范围 |
| --- | --- | --- | --- |
| 窗口 | `window` | 标题、显示/聚焦、最小化/最大化/恢复/全屏、位置/大小/限制、拖动、装饰与按钮、光标、提示框 | 真机和模拟器已验证缩放/恢复、前后台生命周期；模拟器另验普通光标，其他命令需专项验证 |
| 文件选择 | `files` | Viva OpenFiles / OpenDirectory / SaveFile；MyGo Dialogs | 原生接线与 HAP 插件装配已编译；选择/取消、URI 授权和后续文件访问尚需专项验证 |
| URL / 文件打开 | `url` | Viva OpenURL / SchemeHandlerAvailable；MyGo Shell 和 scheme 查询 | 模拟器查询实际执行；外部启动、reveal 需专项验证 |
| 通知 | `notification` | 两框架通知提交；MyGo 按 id / 全部撤销、配置 scheme 的点击回调 | 编译；展示/权限和重启后撤销需专项验证；点击回调已连接；操作和真实通知交互待验收 |
| 显示与路径 | `system-state` | MyGo Screen / bundle code dir | 真机和模拟器探针返回真实显示器和非空代码路径；全局鼠标位置尚未接入 |
| 应用控制 | `app-control` | 隐藏 Ability、应用主题模式 | 编译；主题切换需专项验证 |
| 剪贴板 | `clipboard` 原生扩展 | 两框架普通 API 与编辑器复制/剪切/粘贴、格式/订阅 | Viva / MyGo 真机及模拟器原生复制/剪切/粘贴往返已验证；图片、HTML、跨应用权限及销毁期间回调仍需专项验证 |

原生插件选择在 `native/CMakeLists.txt`；`internal/driver/cgo/plugins.c` 负责调用已有类型化 C facade，
`plugins.go` 复制回调结果并转换成 `internal/services` 类型。两适配器的 `services.go` 翻译框架契约。
通用 driver 不解释框架 UI、scene 或业务模型。

`native/entry.c` 在绑定宿主前注册插件。HAP 的 `build-profile.json5` 声明对应 HAR 模块，
EntryAbility 安装匹配的 LazyPlugin 列表；只链接 C facade 而不安装配套 ArkTS 插件不能工作。
本地插件使用 workspace 依赖，通过 `ohpm-rs` 安装。

窗口插件的 ArkTS `move-requested` / `close-requested` 同步事件原先缺少 C 契约，现已补入生成器与类型化 facade。
`WindowStartDrag` 已通过 `on_move_requested` 接入；关闭请求投递给 Go 串行执行器，再由框架决定退出。
尚未产出应用帧时保留系统关闭默认行为，避免错误页或未启动应用阻止关闭。
这两个反向契约与新增模型也纳入 C/N-API 的 ASAN 协议回归。

`WindowResizable`、`WindowMinimizable`、`WindowMaximizable`、`WindowClosable` 复用 `OHAbility_Window_SetDecorationFlags`；`WindowHeaderVisible`、`WindowTitlebarButtonsVisible` 复用 decorations 契约。七项 action 均已连接到原生驱动，逐项交互效果仍需专项验收。背景色与图标继续复用已有 C facade。

## 真机验证

目标 `3QC0124B20000099`，驱动 `OpenGL ES 3.2 B312 | Maleoon 916`；`evidence/local/{ability-device,viva-device,viva-ime-device,viva-clipboard-device,mygo-device,mygo-ime-device,mygo-clipboard-device}` 七个套件均为 `PASS`。六项 Viva / MyGo 记录的 HAP SHA 前缀为 `2124df4d7128`，Ability 独立产物为 `0b29fee81c4c`。

字体探针 `native-font-probe=6/6`；插件诊断记录如下，格式数随快照为 0 或 1：

```text
ability-c-plugins=4/4 displays=1 clipboard-formats=0/1 clipboard-watch=1 accessibility=font-scale:1,enabled:false,touch-explore:false autostart=false deeplink=1 menu=1 shortcut=1 statusbar=1 webview=1 error=""
```

两框架均验证系统中文 IME 输入 `你好小连`、退格至 `你好小`，以及原生剪贴板复制/剪切/粘贴往返；Viva 同时观察到变化订阅回调。`internal/typography` 已支持 TTC 集合首个 face 的解析。各套件产物、输入及探针范围见 [验证记录](validation.md#真机结果)；`statusbar=1`、`webview=1` 仅表示接口与回调接线通过。

## 剪贴板的兼容差异

本地 ArkTS ClipboardPlugin 已只保留注册，旧桥路由不再实现内容操作，因此不能直接调用早期 C 生成桥得到完整能力。
新增实现放在 Ability C 的 `plugins/clipboard/src/native.c`，公开头为 `oh_ability_clipboard_native.h`：

- 使用 OH_Pasteboard / UDMF，native snapshot / builder 明确 Close，读出数据为独立复制；Go 层只做转换。
- 支持 plain / HTML / PNG 与原生 PixelMap 转换 / 自定义格式；UDS file URI 使用独立记录，SDK 转换接收路径，文件访问仍受系统授权约束。
- observer 在原生服务线程仅向 Go Session 投递；不调用 UI / N-API，不保留 Go 指针。
- 内容访问被拒绝时返回真实错误，不使用进程内假剪贴板。
- 不依赖 clipboard HAR。原有生成桥保留兼容，但不会用于本库内容操作。

原生 SDK 要求带 context 的 observer 配套 finalize；当前插件将 context 的释放交给 finalize，先取消订阅再销毁。
MIME 列表由 pasteboard 对象持有，Go 在释放对象前复制。依据为
[OpenHarmony 原生实现](https://github.com/openharmony/distributeddatamgr_pasteboard/blob/master/interfaces/ndk/src/oh_pasteboard.cpp)。
API 13 支持原生剪贴板，格式元数据查询使用 API 14；本工程最低配置 API 20。

## 线程、错误与兼容

异步桥用 token 找到 Go 的等待结果，C 回调返回前复制借用的字符串、文件列表和显示数据。
主线程能力通过 C 桥调度到 ArkTS 原线程，不跨线程保存 napi_value。窗口操作在宿主队列执行，避免持有 GL 上下文时等待系统窗口重排。

窗口插件在当前模拟器对全局 pointer visible 返回不支持。普通光标只设置 style；仅应用确实隐藏过光标才恢复显示。
显隐失败保持先前状态并报告错误，不把拒绝结果缓存成成功。
SDK pointer style 的 LOADING 值为 42，普通等待光标按该值映射。

`service-error` 会保留原生错误，并使验证脚本失败；框架 void 方法不能把错误返回业务时会记录在该诊断中。
插件异步取消/错误依赖 Ability C 的 session 取消协议；还需补齐所有系统服务在销毁中的专项覆盖。

## 后续能力与 Step 3B 边界

| 现有 C 插件 | 已连接 / 验证范围 | 剩余边界 |
| --- | --- | --- |
| `webview` | 两框架创建/导航/控制、初始化脚本、协议消息、布局；MyGo WebViewAvailable 按接口检测；真机接口/回调接线探针通过 | 精确 clip/covers、Cookie 属性和 PDF 选项已补接线；独立 store、导航拦截决策、动态脚本更新和页面交互仍需专项验收 |
| `menu`、`statusbar` | MyGo 菜单/自动化、两框架状态栏模型与更新、点击路由和清理；真机菜单设置/清理与状态栏回调接线探针通过 | 状态栏原生仅支持一个项目和有限菜单结构；可见交互与点击仍需验收 |
| `global-shortcut` | MyGo accelerator 规范化、注册、注销、触发与关闭清理；真机注册/查询/注销通过 | 实际按键触发、系统权限与冲突仍需验收 |
| `deep-link`、`autostart` | 两框架启动 URL、后续 URL 回调与登录启动查询/修改；真机 URL 查询与 autostart=false 通过 | 实际 Want、权限和系统设置修改仍需验收 |
| `accessibility` | 状态查询、ReduceMotion 订阅、两框架语义树、动作与 live announcements；新增接线已通过单测与原生编译 | 新增 provider / 动作 / motion 的设备运行验收尚未完成 |
| `permission`、`process` | 独立可选服务、类型化请求/结果与 HAP 注册 | 探针仅检查接口存在，不弹权限对话框或重启应用 |
| `resource`、`screenshot` 等 | 文件资源、系统截图基础能力 | 与框架对应接口及实际权限/URI 生命周期 |

多窗口渲染要先扩展通用 Surface 身份、事件路由和上下文调度，窗口插件的 create 不能替代这些工作。

本次 Category 1 / 2 接线增加 `OHAbility_Secret*` 机密存储、float PCM 音频流与系统声音、原生 drag/drop 事件、32-bit ID 映射的 accessibility tree/action、ReduceMotion / Viva settings observers，以及原生 WebView back/forward/stop/history 查询。音频写入在队列满时等待，Close 可以终止等待；秘密与音频可从任意 goroutine 调用。

C 拖放接口仅支持文本与文件 URI、copy/move，没有原生取消或拒绝当前目标的操作。MyGo CancelDataDrag 只取消应用回调（exactly once），保留源占用直到原生 DragEnd，避免晚到事件结束下一次拖动；不能宣称系统拖影已立即消失。文件 URI 转路径不会授予文件访问权限。HighContrast 仍无独立原生查询。新增探针检查 secrets roundtrip、a11y tree/clear、drop enable/disable、silent audio write/close；它们的 `=1` 必须来自实际运行结果，编译通过不表示运行验收通过。

系统代理原生查询与 API 23+ idle running lock 新增于本轮主线对齐。应用须声明 GET_NETWORK_INFO / RUNNING_LOCK 权限；静态代理、排除规则与 PAC 拒绝路径有宿主测试，运行锁具名契约有 C 协议检查，真实系统策略和强制休眠仍需新包验收。

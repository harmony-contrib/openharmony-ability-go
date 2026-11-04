# Ability C 插件复用

可以复用，并已把系统能力集中到 Ability C 插件。框架核心只看到通用后端契约，业务只连接各自适配器。

## 当前连接

| 能力 | Ability C 插件 | Go / 框架映射 | 验证范围 |
| --- | --- | --- | --- |
| 窗口 | `window` | 标题、显示/聚焦、最小化/最大化/恢复/全屏、位置/大小/限制、光标、提示框 | 编译；模拟器已验证普通光标和实际窗口缩放/前后台生命周期，其他命令需专项验证 |
| 文件选择 | `files` | Viva OpenFiles / OpenDirectory / SaveFile；MyGo Dialogs | 原生接线与 HAP 插件装配已编译；选择/取消、URI 授权和后续文件访问尚需专项验证 |
| URL / 文件打开 | `url` | Viva OpenURL / SchemeHandlerAvailable；MyGo Shell 和 scheme 查询 | 模拟器查询实际执行；外部启动、reveal 需专项验证 |
| 通知 | `notification` | 两框架通知提交；MyGo 按 id 撤销 | 编译；展示/权限和重启后撤销需专项验证；点击/操作回调尚未连接 |
| 显示与路径 | `system-state` | MyGo Screen / bundle code dir | 模拟器探针返回真实显示器和非空代码路径；全局鼠标位置尚未接入 |
| 应用控制 | `app-control` | 隐藏 Ability、应用主题模式 | 编译；主题切换需专项验证 |
| 剪贴板 | `clipboard` 原生扩展 | 两框架普通 API 与编辑器复制/剪切/粘贴、格式/订阅 | 系统真实快捷键往返已验证；图片、HTML、跨应用权限及销毁期间回调仍需专项验证 |

原生插件选择在 `native/CMakeLists.txt`；`internal/driver/cgo/plugins.c` 负责调用已有类型化 C facade，
`plugins.go` 复制回调结果并转换成 `internal/services` 类型。两适配器的 `services.go` 翻译框架契约。
通用 driver 不解释框架 UI、scene 或业务模型。

`native/entry.c` 在绑定宿主前注册插件。HAP 的 `build-profile.json5` 声明对应 HAR 模块，
EntryAbility 安装匹配的 LazyPlugin 列表；只链接 C facade 而不安装配套 ArkTS 插件不能工作。
本地插件使用 workspace 依赖，通过 `ohpm-rs` 安装。

窗口插件的 ArkTS `move-requested` / `close-requested` 同步事件原先缺少 C 契约，现已补入生成器与类型化 facade。
默认不从内容区发起系统窗口拖动；关闭请求投递给 Go 串行执行器，再由框架决定退出。
尚未产出应用帧时保留系统关闭默认行为，避免错误页或未启动应用阻止关闭。
这两个反向契约与新增模型也纳入 C/N-API 的 ASAN 协议回归。


## 剪贴板的兼容差异

本地 ArkTS ClipboardPlugin 已只保留注册，旧桥路由不再实现内容操作，因此不能直接调用早期 C 生成桥得到完整能力。
新增实现放在 Ability C 的 `plugins/clipboard/src/native.c`，公开头为 `oh_ability_clipboard_native.h`：

- 使用 OH_Pasteboard / UDMF，native snapshot / builder 明确 Close，读出数据为独立复制；Go 层只做转换。
- 支持 plain / HTML / 编码图片或自定义格式的多 record / 多 representation；当前 URI 只是序列化内容，尚未承诺系统文件授权语义。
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

## 可以继续复用但尚未接入

| 现有 C 插件 | 能帮到的部分 | 仍需适配的部分 |
| --- | --- | --- |
| `webview` | 创建/导航/控制、native controller / 协议等 | MyGo IPC、会话、请求/响应、位置与焦点；Viva NativeViews。当前 MyGo WebViewAvailable 为 false |
| `menu`、`statusbar` | 菜单/托盘模型与操作 | 框架菜单角色、状态更新、点击分发及系统生命周期 |
| `global-shortcut` | 注册和触发桥 | 框架 accelerator 翻译、注销与事件路由 |
| `deep-link` | scheme 注册与 Want 事件 | MyGo 应用 handler、启动前缓存和重新激活 |
| `accessibility` | 系统无障碍状态等 | 框架语义树、原生 provider、焦点和动作；仅查询状态不足以接入 UI 无障碍 |
| `resource`、`permission`、`screenshot` 等 | 文件资源、权限和系统截图基础能力 | 与框架对应接口及实际权限/URI 生命周期 |

多窗口渲染要先扩展通用 Surface 身份、事件路由和上下文调度，窗口插件的 create 不能替代这些工作。
拖放需要 XComponent / ArkUI 的拖放事件、UDMF 数据与框架 transfer 约定，当前未完成。
机密存储、完整系统偏好、媒体服务等也不能仅凭现有插件存在就宣称已支持。

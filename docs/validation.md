# 验证记录与能力边界

日期：2026-11-04。当前完成通用自定义后端扩展、两框架原生 GLES 路径及部分系统插件接入，**尚未完成全部平台能力**。
每条证据对应独立构建快照；完整工具链、源树摘要与 native / HAP SHA-256 见 [validation-artifacts.json](validation-artifacts.json)。
本地原始日志和 JPEG 保存在 `evidence/local/`，该目录不提交版本库；仓库中的 JSON 保留每条证据的相对路径和产物摘要。

## 环境

- DevEco Studio 26.0.0.821，API 26；MateBook Pro UI 模式模拟器 7.0.0.107，arm64，屏幕 3120×2080，scale 1.9。
- 使用 go-patch 打包的 Go 1.27.3，`GOOS=openharmony`、`CGO_ENABLED=1`；版本与 patch SHA 见 [source-pins.json](source-pins.json)。
- 安装 `entry-default-unsigned.hap`，无需签名；所有命令显式指定 `127.0.0.1:5555`。
- 原生驱动实际报告 `OpenGL ES 3.0 (4.1 Metal - 89.4) | Mali-G77`。本次未验证真机 / Vulkan。

## 模拟器结果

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
同时验证了 11 个字体 family、应用字体注册及 37px inline object 的位置；这不能替代完整双向编辑、TTC、多行复杂排版专项。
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

ASAN 的 host suite 不包含新增剪贴板 NDK 对象；该扩展由 SDK 编译和上述模拟器真实快捷键 / 订阅验证覆盖，尚无 NDK 对象的 ASAN 结论。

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
| 多窗口 UI | 当前一个 native module / XComponent；需扩展 Surface 身份、路由和 GPU 调度，第二窗口明确拒绝 |
| WebView / Viva NativeViews | 当前不支持；需将现有 webview 插件与框架 IPC、会话、协议、位置/焦点连接 |
| 原生菜单、状态栏/托盘、全局快捷键、deep link | 有可复用插件，尚未完成模型与回调适配 |
| 拖放 / 无障碍 | 需传递框架 transfer 生命周期、语义树和动作；系统状态查询不足以完成 UI 能力 |
| 系统服务完整性 | 机密存储、媒体、完整偏好、文件图标、通知点击/操作回调、部分窗口初始选项等仍未完成 |
| 字体 / 输入完整性 | TTF / OTF 注册已连接；TTC、完整 bidi 编辑、多指/触控笔等仍需实现或专项验证 |
| 剪贴板完整性 | 外部 pixel-map 到 PNG、文件 URI 权限语义、跨应用权限等未完成 |
| Offscreen | Viva 提供通用扩展契约，OHOS 具体 offscreen 实现未提供 |
| 生命周期语义 | Hosted Run 注册后返回；依赖阻塞 Run 或其后 defer 的业务需调整。MyGo App / 字体单例重启需重启进程 |
| Vulkan / 真机 | 尚未实现 Vulkan 后端或完成真机运行验证 |

框架核心只增加通用自定义后端边界，OHOS 实现保留在外部适配库。
当前原生 UI 和插件接入成果不能标记为“Viva / MyGo 所有能力全部完成”。

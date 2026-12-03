# 架构与 Ability C 插件复用

框架核心保持平台无关与通用后端契约；OpenHarmony 宿主、原生驱动及框架适配器全部留在外部仓库。
业务仅连接适配器，继续使用原框架 UI、布局、文本与应用 API。

## 两层结构

```mermaid
flowchart TD
  V[Viva 原应用与控件] --> VB[host / host.scene / host.render / host.raster]
  M[MyGo 原应用与控件] --> MB[host / host.text / host.render / host.gles / host.media]
  VB --> VA[adapters/viva]
  MB --> MA[adapters/mygo + 原 GL renderer]
  VA --> H[internal/host & internal/services]
  MA --> H
  H --> D[internal/driver/cgo · EGL / 字体 / IME / 视频 / 音频]
  D --> P[Ability C 插件]
  D --> C[NativeAbility / XComponent]
  P --> C
```

### 通用宿主层（`internal/host`、`internal/services`）

- 不导入 UI 框架，不含 cgo。
- 每个原生模块维护一个 `Session` 与单个 Ability C 状态；事件、帧调度与生命周期由单一执行器串行分发。
- 任务队列有界、帧请求合并，空闲时不启动轮询定时器。
- Surface 创建、尺寸变化和销毁递增世代号，拒绝过期帧提交；仅位置变化不重建 GPU 资源。
- 缺失的可选能力显式返回 `ErrUnsupported`。

### 原生驱动层（`internal/driver/cgo`、`internal/gpu`、`internal/typography`、`internal/driver/audio`）

- EGL / GLES 3 上下文通过互斥租约管理：创建、绘制、截图与资源释放分别获取租约，UI 回调不持有 EGL，支持回调内同步关闭窗口。
- 支持 SDR、Display P3 与 BT.2020 PQ 输出协商；配置或绘制失败时回退 SDR。截图使用独立缓冲，不更改窗口颜色模式。
- 字体通过 OHOS 原生排版与字形光栅化接口提供，返回 Go 自有数据；IME 使用 UTF-16 周边文本与选区，并基于 XComponent 实际屏幕原点上报光标区域。
- N-API 回调仅在原线程执行，不跨线程保留 `napi_value`，C 层不保留 Go 指针，借用字符串与数组在回调返回前复制。

### 框架适配器（`adapters/mygo`、`adapters/viva`）

| 维度 | MyGo（`adapters/mygo`） | Viva（`adapters/viva`） |
| --- | --- | --- |
| 构建标签 | `mygo_host` | `viva_host` |
| 后端注册 | `github.com/egoist/mygo/host.Use` | `github.com/vivaui/viva/host.Use` |
| 宿主循环 | `HostedBackend.RunHosted`，关闭时触发 `stopped` | `HostedBackend`，由窗口关闭收尾 |
| GPU 渲染 | `host/render.Factory` + `host/gles` 复用原 GL renderer | 消费原 painter 帧，在 `adapters/viva/internal/render` 中以 GLES 3 绘制 |
| 字体 | `host/text.UseFontProvider` 接入原生排版与字形 | 原 `TextEngine` 接入原生排版与字形 |
| 视频 | `host/media.UseFactory` + `host/gles` 接入 Ability C AVPlayer | — |

## Ability C 插件复用

原生插件在 `native/CMakeLists.txt` 静态链接，`native/entry.c` 在绑定宿主前注册；HAP 的 `entry/oh-package.json5` 引入对应 OHPM HAR 依赖（`@ohos-rs/ability` 与 `@ohos-rs/ability-plugin-*`），`EntryAbility.ets` 安装配套 `LazyPlugin`：

| 能力 | Ability C 插件 | 说明 |
| --- | --- | --- |
| 窗口与多窗口 | `window` | 标题、显隐、聚焦、最大/最小化、全屏、装饰与标题栏按钮、光标、子窗口创建与几何 |
| 剪贴板 | `clipboard`（原生 NDK 扩展） | 基于 `OH_Pasteboard` / UDMF 的文本、HTML、PNG/PixelMap、文件 URI 与变更订阅 |
| 文件与 URL | `files`、`url`、`deep-link` | 系统文件/目录选择器、保存对话框、外部打开、启动/后续 URL 回调 |
| 菜单与状态栏 | `menu`、`statusbar`、`global-shortcut` | 菜单栏、右键弹出菜单（含事件步进阻塞）、状态栏项与全局快捷键 |
| 移动导航 | `navigation` | 移动端底部 TabBar（图标/角标/选中态）、顶部导航栏（标题/返回/操作按钮）、推入窗口与路由栈同步 |
| WebView | `webview` | 嵌入 WebView 创建（含 underlay 底层打洞）、导航、脚本执行、自定义协议、Cookie、视口与截图/PDF |
| 系统与无障碍 | `system-state`、`app-control`、`notification`、`accessibility`、`autostart`、`permission`、`process` | 显示器与色域信息、主题/语言/网络/电源状态、系统代理、通知、语义树与动作、权限与进程控制 |
| 机密与媒体 | Ability C 核心（`secrets`、`audio`、`drag`、`video`、`camera`） | 机密存储、OHAudio 音频流、原生拖放、AVPlayer 与摄像头 OES 纹理导入 |

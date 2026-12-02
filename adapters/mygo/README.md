# MyGo OHOS 适配器

应用在平台装配文件中调用 `Register(name, entry)`，业务继续使用原 `App.Run`、`NewWindow` 与 native UI。
适配器封装 `host.Use`、字体 provider、renderer factory、视频工厂、系统代理和插件服务，不暴露原生句柄。

- 使用通用 `mygo_host` 构建标签；MyGo 核心保持 `CGO_ENABLED=0`，不包含 OHOS 平台代码。
- 通过 `host/render.Factory` 与 `host/gles` 复用原 GL renderer，支持 SDR、Display P3 与 BT.2020 PQ 输出及独立 SDR 截图。
- 通过 `host/text` 接入原生系统字体排版、字形光栅化、字体注册与枚举。
- 通过 `host/media` 与 `host/gles` 将 `ui/video` 接入 Ability C AVPlayer 与 OES 纹理采样。
- 支持多指触控（原始 `TouchDown`/`TouchMove`/`TouchUp`/`TouchCancel` 与双指捏合缩放/旋转 `PointerZoom`）、安全区/键盘 Insets、系统返回拦截、移动端原生导航栏/TabBar，以及内嵌 WebView 底层打洞合成。
- 窗口、多窗口、剪贴板、文件、URL、菜单、状态栏、WebView（含打印）、拖放、无障碍、摄像头与设备/系统状态通过 Ability C 插件连接。
- Hosted 模式下 `App.Run` 注册后返回；App 与字体系统为进程单例，退出后重开需重启进程。

详情见根目录 [README](../../README.zh-CN.md)（[English](../../README.md)）、[架构文档](../../docs/architecture.md) 与 [开发指南](../../docs/development.md)。

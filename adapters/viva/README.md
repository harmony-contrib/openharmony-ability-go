# Viva OHOS 适配器

应用在平台装配文件中调用 `Register(name, entry)`，业务继续使用原 `app.RunCanvas` / `RunApplication`。
适配器封装 `host.Use`、系统字体、GLES 3 渲染与插件服务，不暴露原生句柄或 Ability C API。

- 使用通用 `viva_host` 构建标签，通过 `github.com/vivaui/viva/host`（及 `host/scene`、`host/render`、`host/raster`、`host/media`、`host/filewatch`）与 `audio`、`app/proxy`、`app/singleinstance`、`app/systemauth` 对接；Viva 核心不包含 OHOS 平台代码。
- 原 painter 帧直接进入 `internal/render` 的 GLES 3 渲染器（shader 通过 `scripts/generate-shaders.py` 嵌入），支持层级、按 `ShapesBefore` 绘制顺序交错、裁剪、图片圆角/淡出、硬件解码视频共享纹理与固定网格文本样式，并在每帧重绘后触发 `FramePresented` 驱动动画与触摸惯性滚动。
- 完整透传逐指触控事件（`Device: gfx.PointerTouch` 与 `PointerID`），原生支持 Viva 单指点击、滑块拖动、列表滚动/惯性 Fling、长按上下文菜单与双指捏合缩放。
- 窗口（含标题、图标、装饰、显示器列表、多窗口）、字体动态注册、剪贴板（含图片写入/HTML/文件）、文件拖拽、原生 `inotify` 目录与目录树监听、通知取消与激活、菜单、状态栏、WebView（含 DevTools、同步/异步协议、隐私模式与进程崩溃上报）、音频播放与采集（OHAudio，采集需 `ohos.permission.MICROPHONE`）、视频播放（AVPlayer）、系统生物/PIN 认证（`@ohos.userIAM.userAuth`，需 `ohos.permission.ACCESS_BIOMETRIC`）、系统代理与无障碍通过 Ability C / NDK / N-API 连接。
- Hosted 模式下 `Run` 注册后返回，应用生命周期由 Ability 管理直至关闭。

详情见根目录 [README](../../README.zh-CN.md)（[English](../../README.md)）、[架构文档](../../docs/architecture.md) 与 [开发指南](../../docs/development.md)。

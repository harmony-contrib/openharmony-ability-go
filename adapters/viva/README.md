# Viva OHOS 适配器

应用在平台装配文件中调用 `Register(name, entry)`，业务继续使用原 `app.RunCanvas` / `RunApplication`。
适配器封装 `host.Use`、系统字体、GLES 3 渲染与插件服务，不暴露原生句柄或 Ability C API。

- 使用通用 `viva_host` 构建标签，通过 `github.com/vivaui/viva/host`（及 `host/scene`、`host/render`、`host/raster`）对接；Viva 核心不包含 OHOS 平台代码。
- 原 painter 帧直接进入 `internal/render` 的 GLES 3 渲染器（shader 通过 `scripts/generate-shaders.py` 嵌入），支持层级、裁剪、图片与固定网格文本样式。
- 窗口、多窗口、剪贴板、文件、URL、通知、菜单、状态栏、WebView 与无障碍通过 Ability C 插件连接。
- Hosted 模式下 `Run` 注册后返回，应用生命周期由 Ability 管理直至关闭。

详情见根目录 [README](../../README.md)、[架构文档](../../docs/architecture.md) 与 [开发指南](../../docs/development.md)。

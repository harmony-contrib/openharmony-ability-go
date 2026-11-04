# MyGo OHOS 适配器

应用在平台装配文件中调用 `Register(name, entry)`，entry 使用原 `App.Run` / `NewWindow` / native Content。
适配器封装 `mygo.UseBackend`、字体 provider、renderer factory 和插件服务，业务不操作原生句柄。
使用通用 `mygo_custom_backend` 标签；MyGo 核心保持无 cgo，亦不包含 OHOS 平台实现。

通过可选 `backend/render.Factory` 接入 renderer 生命周期，`backend/gles` 使用已有 GL renderer。
字体扩展位于独立可选 `backend/text`，支持系统字体、注册/枚举、shape、inline object、glyph 与原生选择。
窗口、剪贴板、文件、URL、显示与主题等通过 Ability C 插件连接。

当前仅支持一个 native Content 窗口；WebView、多窗口、拖放、无障碍及部分系统服务仍待接入。
Hosted Run 注册后返回，App / 字体是进程单例，退出后重开需重启进程。
详情见根目录 [README](../../README.md) 和 [验证记录](../../docs/validation.md)。

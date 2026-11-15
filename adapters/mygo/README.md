# MyGo OHOS 适配器

应用在平台装配文件中调用 `Register(name, entry)`，entry 使用原 `App.Run` / `NewWindow` / native Content。
适配器封装 `mygo.UseBackend`、字体 provider、renderer factory 和插件服务，业务不操作原生句柄。
使用通用 `mygo_custom_backend` 标签；MyGo 核心保持无 cgo，亦不包含 OHOS 平台实现。

通过可选 `backend/render.Factory` 接入 renderer 生命周期，`backend/gles` 使用已有 GL renderer。
字体扩展位于独立可选 `backend/text`，支持系统字体、注册/枚举、shape、inline object、glyph 与原生选择。
窗口、剪贴板、文件、URL、显示与主题等通过 Ability C 插件连接。

已接通 native Content、多窗口、WebView、拖放及无障碍接口，平台限制与实际验收状态见
[主线对齐记录](../../docs/mainline-alignment.md)。可选 `backend/media` 工厂将 `ui/video`
连接到 Ability C AVPlayer；普通视频可直接采样解码纹理，模糊／shader 输入按需转换。
支持根据屏幕及视频元数据选择 SDR、Display P3 或 BT.2020 PQ；宽色域／HDR 使用浮点
场景，窗口配置或绘制失败明确回退 SDR。截图使用独立 SDR 缓冲，不更改实际窗口颜色。
源码及宿主验证见[窗口颜色记录](../../docs/validation-window-color-20261116.json)；
真实解码器导入、HDR 显示及新 HAP 回归尚待有效签名和设备验收。
Hosted Run 注册后返回，App / 字体是进程单例，退出后重开需重启进程。
详情见根目录 [README](../../README.md) 和 [验证记录](../../docs/validation.md)。

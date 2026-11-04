# Viva OHOS 适配器

应用在平台装配文件中调用 `Register(name, entry)`，entry 使用原 `app.RunCanvas` / `RunApplication`。
适配器封装 `app.UseBackend`、系统字体、GLES 和服务安装，不向业务暴露原生句柄或 Ability C API。
使用通用 `viva_custom_backend` 标签构建；Viva 核心无 OHOS 平台实现。

原 painter 帧直接进入适配器内 GLES renderer，保留层级/clip、图片版本、文字与固定网格 Mono/Runs 样式。
普通文字和编辑器使用系统字体；编辑状态、撤销历史和控件逻辑由 Viva 管理。
窗口、剪贴板、文件选择、URL、通知等通过通用类型化服务连接 Ability C 插件。

当前一个 Ability 只对应一个 XComponent；NativeViews、多窗口和部分系统服务仍有缺口。
宿主模式 Run 注册后返回，应用由 Ability 持有到关闭。详情见根目录 [README](../../README.md) 和 [验证记录](../../docs/validation.md)。

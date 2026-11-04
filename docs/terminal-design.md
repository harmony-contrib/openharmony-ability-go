# 通用自定义后端与 OHOS 适配

框架先提供完整的、与操作系统无关的后端扩展边界；OHOS 的实现放在外部适配库。
业务仅连接适配器，继续使用原框架 UI、布局、编辑器和应用接口。

## 调用关系

```mermaid
flowchart TD
  V[Viva 原应用与控件] --> VB[app.Backend / BackendServices / TextEngine]
  M[MyGo 原应用与控件] --> MB[backend / backend.text / backend.render]
  VB --> VA[adapters/viva]
  MB --> MA[adapters/mygo + 原 GL renderer]
  VA --> H[内部通用宿主与类型化服务]
  MA --> H
  H --> D[Ability C driver / EGL / 字体 / IME]
  D --> P[Ability C 可选插件]
  D --> C[NativeAbility / XComponent]
  P --> C
```

## 框架扩展边界

| 边界 | Viva | MyGo |
| --- | --- | --- |
| 安装 | `app.UseBackend`，启动前选择自定义实现 | `mygo.UseBackend`，首次后端使用前选择，之后拒绝替换 |
| 默认平台 | 未选择时使用原平台；`viva_custom_backend` 可排除内置后端 | 未选择时使用原平台；`mygo_custom_backend` 可排除内置后端 |
| 宿主循环 | 可选 `HostedBackend`，注册后返回，由窗口 OnClosed 收尾 | 可选 `HostedBackend.RunHosted`，宿主最终调用 stopped 一次 |
| 系统服务 | `BackendServices` 覆盖所有原 native service 入口，缺失操作不回退到桌面实现 | 公开 `backend` 契约与可组合的 Base / WindowBase，未实现能力明确 unsupported |
| GPU | 自定义后端消费原 painter 帧；可选 offscreen 扩展 | Surface 可选实现 `backend/render.Factory`，沿用原 GPU 生命周期；可选 `backend/gles` 连接原 GL renderer |
| 字体 | 原公开 TextEngine，导出原编辑命令辅助函数 | 独立可选 `backend/text`，字体、shape、glyph、注册与渲染选项 |

MyGo 的字体和 renderer 扩展独立导入，不让只用 WebView 的应用承担字体/scene 依赖。
两框架核心均无 OHOS 代码；MyGo 核心无 cgo。示例 overlay 只增加平台装配，不替换原业务入口。
公开后端契约完整不代表某个具体平台已实现全部能力，实际缺口见 [validation.md](validation.md)。

## 内部通用层

- `internal/host`、服务与可选能力契约不导入 UI 框架，也没有 cgo。
- 每个原生模块一个 Session / 一个 Ability C 状态，当前仅路由一个 XComponent。
- Dispatch / Pump / Attach / Close 由单一执行器串行执行；Post / RequestFrame / Stats 支持跨 goroutine。
- 任务队列有界，帧请求合并，空闲不使用固定频率轮询。
- Surface 创建、缩放、销毁递增世代；仅位置变化不使 GPU 资源失效。
- GLES 使用互斥上下文租约；先释放 renderer 资源，再销毁 native surface / window；不以旧世代提交。
- MyGo 的 UI 帧回调不持有 EGL；renderer 创建、绘制和资源释放分别申请租约，支持回调中同步关闭窗口。
- 字体和 shape 返回 Go 自有数组；native 字形和注册字体在明确的 native 生命周期内持有。
- IME 使用 UTF-16 周边文本和选择，适配器转换到框架索引；焦点/Surface 变化后重新绑定 native proxy。
- IME 屏幕坐标基于 XComponent 实际原点；N-API 回调只在原线程执行，不跨线程保留 napi_value。
- 系统服务只复用类型化 Ability C 插件；回调中的借用字符串/数组在返回前复制，C 中不保留 Go 指针。

## 渲染与业务 API

Viva 的 shader、几何解释和纹理缓存位于其适配器；通用 driver 仅提供 EGL / native surface 租约和 proc lookup。
固定网格 Mono/Runs、文字样式、装饰与裁剪均由正式帧适配，已经移除早期显式 unsupported。
MyGo 复用原 scene 和 GL renderer，glyph atlas、GPU 恢复、资源更新仍由框架管理。
Ability 示例使用正常控件和适配器，已移除早期 raw GPU 自绘计数器及 CPU Present 路径。

`Register` 封装 backend / 字体 / renderer 的安装，业务不接触内部原生能力。
宿主模式 Run 返回语义不同于桌面的阻塞主循环，需要业务遵守 Ability 生命周期。

## 插件复用与后续工作

窗口、文件、URL、通知、显示配置和应用控制已连接 Ability C 插件；剪贴板的原生实现也集中在 C 插件。
详细映射、兼容差异和缺口见 [plugin-reuse.md](plugin-reuse.md)，实际检查见 [validation.md](validation.md)。

多窗口仍需扩展通用 Surface 身份和调度；仅调用窗口插件创建窗口并不足以渲染第二套 UI。
WebView 需连接原框架 IPC、会话、协议及位置/焦点；无障碍需提供框架语义树与动作。
拖放需绑定框架 transfer 生命周期和原生事件，菜单/托盘/快捷键需映射模型和回调。
这些工作继续留在外部适配层或通用 Ability C 扩展中，不向框架核心加入 OHOS 分支。
Vulkan 需另行实现 GPU 后端及资源/Surface 生命周期，并在真机验证。

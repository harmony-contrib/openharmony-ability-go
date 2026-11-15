# Viva／MyGo 后续能力补齐，2026-11-15

本轮继续补齐上一轮列出的实现缺口。Ability 本体采用
[PR #128](https://github.com/harmony-contrib/openharmony-ability/pull/128)；Ability C、
Ability Go、Viva 和 MyGo 的适配提交到各自 main。依赖见
[source-pins.json](source-pins.json)，产物及验证见
[validation-followup-20261115.json](validation-followup-20261115.json)。

## 本轮实现

| 能力 | 当前行为 |
| --- | --- |
| 上传流 | C 新增 `BindDuplex`／`ReadUpload`／`CloseUpload`，请求头到达即交给处理器；每个上传保留一个 64 KiB 缓冲，不再限制总上传长度为 64 MiB 或固定 32 个活跃请求。Go／MyGo 使用 `io.ReadCloser`，结束、取消及关闭唤醒读者；移除适配层固定 30 秒期限。旧 `BindStream` 维持兼容行为。 |
| PAC 候选故障切换 | 保留 PROXY／HTTP／HTTPS／SOCKS5／DIRECT 顺序；仅在取得目标连接前的 dial 失败尝试下一项。不重放已发送请求、不因 HTTP 状态或证书错误切换，不隐式追加 DIRECT。环境及 loopback 规则优先。MyGo updater／fetch／websocket 和 Viva 的可选 transport 接口接通；客户端可早于宿主创建。 |
| 原生视频帧 | C 提供引用计数的 consumer-buffer lease；Go 不在解码 worker 中强制转换所有像素。MyGo 通过仅 custom GLES 构建可用的 `UseVideoUpload` 和 opaque token 上传；GPU 导入失败才恢复 CPU 像素。旧帧、更换、关闭和正在上传的 lease 均有明确所有权。 |
| 10-bit／HDR 输入 | CPU 增加 P010／P010-VU／RGB10A2，GPU 用 EGLImage／external texture 转换；支持 PQ／HLG、范围、色域和旋转。输出仍是框架的 SDR RGBA8，色调映射采用 203 nit 参考及 1000 nit shoulder。不是 HDR 显示保真，也不是端到端零复制。 |
| WebView 数据清理 | Ability 新增三个具名 action：默认资源缓存、JavaScript 存储、HTTP 认证缓存；C 由 Rust AST 生成，Go 提供对应可选服务。无需已有控制器；不把资源缓存当作 CacheStorage，不冒充 MyGo 的完整 `SiteDataAll` 或选择性掩码。 |
| 跨应用拖放条目 | 文本、文件 URI、超链接、HTML 及自定义二进制均保留 UDMF record 分组；结构化格式优先于旧摘要，避免重复。URI 列表保留多 URL／注释；单个文件、链接另带原生类型。仍支持 1024 个 item，最多 4096 个 representation、16 MiB；重复 native alias 不引发 Go `transfer.NewItem` panic。 |

C 不保存 Go 指针。视频和代理均保持可选；MyGo 的通用框架接口没有引入 OHOS 代码。
视频验收探针也已改用 owned lease，逐帧释放并验证关闭播放器后保留帧仍可读取。

## 验证范围

日志根目录：`build/capability-followup-20261115/`。首次失败及后续修正分别保留。

| 检查 | 结果 |
| --- | --- |
| C core／生成插件 ASAN，duplex／video ASAN+UBSAN | 通过；覆盖 >80 MiB 上传、40 并发请求、关闭／取消／晚到回调、帧关闭后生命期、10-bit 边界及色彩转换 |
| C 生成检查及 SDK 构建 | 23 插件、223 对象、146 action、32 事件；full／trimmed／core 及带 video 的代表原生库分别验证 |
| Ability | 三个 OHOS 架构 Clippy、prek 通过；PR 的 Lint 通过；原有 14 个 BuildProfile.ets 改动保留 |
| Go 根模块、MyGo／Viva 适配器 | race／vet 通过；包含 PAC POST body 只关闭一次、禁止已发送请求重放、GPU 帧生命期、协议大上传和拖放分组 |
| MyGo | macOS／Linux／Windows build+vet、production／wasm vet 通过；后续代理初始化时序修复另跑三平台及 wasm 相关包 vet 和 race |
| 默认应用体积 | counter-native 9,970,226 → 9,970,226 bytes；hello 9,765,058 → 9,765,058 bytes。相同 release flags，关闭 VCS 元数据，`-dumpdep` 图无新增／删除边，未使用的可选功能不进入应用 |
| GLES shader 宿主执行 | ANGLE GLES 3／Apple M2 Max Metal 通过 12 个 transform、alpha、PQ／HLG；使用 2D sampler，只验证 shader 数学，不证明 OHOS allocator／EGLImage 导入 |
| 真实 HAP | 代表包记录见下；编译／打包与真机运行分别记录，未展开其余示例或架构 |

MyGo 完整套件的历史 Xcode 26 要求和超时记录仍保留；不声称整个框架全套测试已绿。
本轮也不把宿主替身、旧包运行或外部 ANGLE 的结果当成新 HAP 的运行结果。

## 代表包和当前运行阻塞

- 路径：`build/capability-followup-20261115/representative-3/integration-arm64.hap`
- HAP SHA-256：`db0e8ad5b7f9c80e35de370bc9151c91251a00c857cbc272c0e854f7408b7667`
- 原生库 SHA-256：`5b41ae18d2cd8a8def8ac7afdce6e76f561f8a98efcafa507cf1edf739cdad87`
- 构建：native／HAP 均成功；设备安装：`9568320: no signature file`。
- 前两轮新包也因相同签名校验失败；三轮日志、命令和输入摘要均保留。

构建使用 go-patch Go 1.27.3、DevEco Studio 26.0.0／API 26 SDK、HAP compatibility 20；
真机为 `2LQ0223A26006180`（ALN-AL00，API 26，OpenHarmony-7.0.0.111）。
项目 `signingConfigs` 仍为空，缺少该 bundle／设备适用的 HarmonyOS 调试签名。
新包未进入启动及功能回归，不得标记为运行通过。

```sh
export OHOS_GO_ROOT=/path/to/packaged/go-patch
export DEVECO_STUDIO_HOME=/Applications/DevEco-Studio.app/Contents
export ABILITY_C_ROOT=/Volumes/PSSD/code/go/openharmony-ability-c
export ABILITY_ARKTS_ROOT=/Volumes/PSSD/code/southorange/openharmony-ability
export GOMAXPROCS=4 CMAKE_BUILD_PARALLEL_LEVEL=4 GOTOOLCHAIN=local LC_ALL=C LANG=C
python3 scripts/build-native.py --example integration --arch arm64
python3 scripts/build-hap.py
# 本地有效签名准备好后，先验收这个代表包：
python3 scripts/build-hap.py --signed --target 2LQ0223A26006180
```

签名后先检查启动、内存／文件视频、暂停跳转／循环／关闭、GPU 导入和 CPU 回退，
再运行真实 WebView POST／大上传／重复响应头／取消、跨应用多条目拖放、PAC 候选、
Cookie／精确清理接口，以及上一轮通知／光标／菜单功能。代表包通过后再展开其他包；
PC 状态栏及菜单专属能力必须在支持对应系统能力的设备验证。

## 仍不能宣称完成的范围

- **运行验收待完成**：新包被签名校验阻塞；GPU allocator、真实协议回调和跨应用交互尚未在这台手机验收。
- **公开 SDK 的契约边界**：API 26 未提供独立命名 WebView profile、完整／选择性 SiteData 清理、任意文本角标、任务栏进度、保存框内嵌 checkbox、自启动任意参数、保密剪贴板禁止历史、强制结束正在进行的原生拖放手势的等价公开接口。对应操作继续明确返回 unsupported，不作假成功。默认清理原语详见 WebStorage.deleteAllData、WebviewController.removeAllCache 和 WebDataBase.deleteHttpAuthCredentials；它们不承诺 HSTS／DRM／ServiceWorker 全量删除。
- **视频性能／输出边界**：当前 GPU 路径避免 CPU 像素映射，但仍有 GPU 转换拷贝，输出 SDR RGBA8。直接采样 decoder texture、HDR 显示保真尚未实现；它们不能归类为“系统明确不支持”，也不能用当前结果冒充。这两项属于性能优化／现有 SDR 渲染契约之外的扩展，不是已接通主线视频接口的额外公开操作。
- **系统及设备差异**：手机不具备 PC 状态栏；物理鼠标、焦点权限、通知授权和系统菜单层级规则仍适用。SDK 没有 response drain 通知，流式写出不等于网络级背压保证。

前两轮代表包及源码摘要保留在机器记录中。文档／依赖 pin 的后续提交不会被冒充为新包的运行证据。

## 追加补齐：多屏几何与 WebView 焦点

本阶段的产物及输入快照见 [追加验证记录](validation-remaining-20261115.json)。以下为新实现和宿主验证，尚不代表设备回归通过。

- Ability 新增具名 `get-geometry-on-display`／`set-bounds-on-display` action；区分窗口外框、原生内容和嵌入组件区域。指定不存在的显示器会报错；隐藏独立窗口只更新创建参数。旧 `move-to` 契约保持不变。
- Ability C 增加 API 20 显示器原点快照和 `CreateSubWindowOnDisplay`，保留原创建参数结构。拖放同时携带组件内、全局桌面物理坐标；新增字段仍在既有事件 union 容量内。
- MyGo 与 Viva 使用统一的混合 DPI 坐标空间：原点按最小显示缩放、屏内偏移按该屏缩放。覆盖屏幕／鼠标、窗口创建／移动／内容边界、MyGo 物理窗口状态保存恢复和跨屏拖放；查询重新读取布局，显示器缺失不伪造坐标。
- MyGo WebView 焦点进入支持同源 iframe、开放 Shadow DOM、slot、radio 组、编辑宿主及页面自行重定向焦点。22 类页面的 Tab／Shift+Tab 入口与真实 Chromium 按键对照，共 44 个检查通过。跨源、封闭 shadow tree 和所有浏览器内部可聚焦目标的完整语义仍不承诺。

验证：C core／生成插件 ASAN、显示器 ASAN+UBSAN、full／trim／core SDK 构建通过；C 拖放布局三架构语法检查通过。Go 根模块、MyGo／Viva 适配器 race／vet 通过；Ability 三架构 Clippy、ArkTS lint 及实际提交钩子通过。框架 MyGo／Viva 主线未修改，本阶段无需重新计算其默认应用体积。

新代表包 `build/remaining-capabilities-20261115/representative-1/integration-arm64.hap`：

- HAP SHA-256：`f6009e3d027fa97219714ecb7231100784917302f288a07f1e0bbd3c4ce715e0`
- 原生库 SHA-256：`c0dce4323e4663a225aed9027ed2b75dc5794f627e144b942132afa0a7ec34ff`
- native／HAP 构建通过，压缩包内原生库哈希与构建记录一致。
- 指定真机 `2LQ0223A26006180` 在线；安装返回 `9568320: no signature file`。HDC 退出码 0 不等于安装成功；未启动、未做功能回归，也未展开其他 HAP。

HDR 保真输出、解码纹理直接采样、完整焦点边界及上文列出的 SDK 契约差异仍需继续处理。多屏源码及浏览器测试通过不能替代真实扩展屏、ArkWeb 和已签名 HAP 的运行验收。


## 追加补齐：真实刷新率与解码纹理视图

验证与构建输入见 [本阶段记录](validation-refresh-video-20261115.json)。

- Go 保留系统显示器刷新率；MyGo 按窗口所属显示器读取并缓存，跨屏、显示模式／工作区
  变化、配置变化和回到前台时失效。未知、断开的显示器、无效数值与关闭窗口返回 0，
  不再伪造 60Hz，也不在每帧查询原生服务。
- 接通 Ability 既有 system-state 通知，通过宿主串行队列派发，调用 MyGo
  `DisplaysChanged`；Viva 同时更新所有窗口的桌面坐标快照。
- Ability C 提供拥有独立 decoder lease 的 `VideoNativeFrameImportGL`／`VideoGLFrame`，
  返回 external OES 纹理、裁剪／旋转、传递函数、色域和范围；错误 context 不释放句柄，
  正常释放等待 GPU 读取完成。原有 SDR `UploadGL` 复用导入层。Go 通过可选接口接通。
- C ASAN/UBSAN 覆盖导入失败、GL 绑定恢复、12 种方向、PQ／HLG 元数据、原帧释放后持有
  和 context 不匹配；三架构 SDK 语法检查通过。Go 根模块、两个适配器 race／vet 通过。
  ANGLE 上原有 12 种方向、alpha、PQ／HLG shader 回归通过；这不是 OHOS allocator 验收。
- 首次 SDK 构建发现格式化工具移动 GLES 扩展头到基础类型之前，修复后 arm64 integration
  原生编译／链接通过。失败日志和修复后的日志均保留。

本阶段没有启动新的 HAP 打包／安装轮次，之前代表包的签名阻塞保持单独记录。
直接纹理视图已具备，但 MyGo 渲染器尚未使用 external sampler；应用仍走 SDR GPU 转换路径。
因此**解码纹理直接渲染与 HDR 保真输出仍未完成**。MyGo／Viva 框架仓库未改动。

## 追加补齐：MyGo 解码纹理直接渲染

本阶段记录见 [直接渲染验证](validation-direct-video-20261115.json)，日志和原生库保留在
`build/direct-video-20261115/`。上节“渲染器尚未使用 external sampler”的源码状态由本节更新。

- MyGo custom GLES 增加可选 `UseVideoSampler`，普通视频绘制直接读取解码纹理，不创建
  中间 RGBA 纹理。方向、裁剪、范围、PQ／HLG 到 SDR、透明度处理都在采样路径内完成。
- 渲染器先转换并预乘每个像素，再插值，避免半透明边缘偏色。模糊和自定义着色器的
  sampler2D 输入按需转换；同一轮渲染重复使用同一帧不会重复导入。正常和错误返回前
  都释放 owned lease，等待 GPU 读取完成。关闭播放器后，已导入帧仍可完成绘制／转换。
- Ability Go 注册 importer，并将 RGB 采样帧标记为非 NV12，修复误跳过视频模糊。
- Ability C 修复 GLES 3 的 sampler 状态查询、SDR limited-range 归一化及 external sampler
  精度。宿主 GLES 执行发现了这些问题及透明边缘差异，首次失败和修复后的结果均保留。

验证：MyGo macOS／Linux／Windows build+vet、production／wasm vet、custom backend／GPU／
scene／audio 测试通过；适配器 race 测试通过。ANGLE 场景对照覆盖 12 种方向、透明度、
裁剪、像素化、模糊、普通图片／自定义 shader 混合、canvas、局部重绘、绘制错误释放及
PQ／HLG／limited-range，共 52 次导入／释放和 24 次按需转换。ANGLE 使用 sampler2D
替身，**不证明 OHOS EGLImage／解码器 allocator 或 external sampler 的设备行为**。

默认应用体积保持不变：macOS counter-native 9,970,226、hello 9,765,058 bytes；Linux
counter-native 10,137,863、hello 9,789,703 bytes。Linux native 的 dumpdep 变化来自原上传
函数拆分及方法名称元数据，未引入 external sampler 实现；其他三项依赖边均无变化。

C ASAN／UBSAN、三架构 SDK 语法检查通过；arm64 integration 原生编译／链接通过，
原生库 SHA-256 为 `564d04d8979718137afa5a754d8b6cb2a2ceee57252de9c1967dda86dd5f3da0`。
没有另起 HAP 打包轮次；之前签名失败的代表包仍不是运行通过证据。
**直接渲染源码已接通；真机验收、HDR 保真输出和其他未完成项目继续保留。**

高对比度的边界另作澄清：系统本身有该设置，但官方
[`accessibility.config.highContrastText.get`](https://github.com/openharmony/docs/blob/master/en/application-dev/reference/apis-accessibility-kit/js-apis-accessibility-config-sys.md)
属于系统 API，非系统应用调用会返回 202。API 26 公开 Drawing 接口支持设置／跟随系统
的文字高对比度渲染模式，不能据此直接读取系统偏好。目前普通应用适配器的高对比度
偏好仍未读出，不能把默认 false 当作已查询的系统状态，也不能说系统没有该能力。

## 追加补齐：HDR 浮点视频转换与显示器色彩查询（2026-11-16）

本阶段证据见 [HDR 底层验证](validation-hdr-color-20261116.json)，产物与日志保存在
`build/hdr-color-20261116/`。这是 HDR 呈现链路的底层补齐，**窗口 HDR 输出仍未完成**。

- Ability C 新增 `VideoNativeFrameUploadGLWithOptions`，可将解码帧转换为预乘扩展
  sRGB 的 RGBA16F／RGBA32F 纹理。保留 HDR 高光和宽色域转换产生的负值／超出 1
  的分量；8-bit／整数目标明确拒绝。参考白、HLG 参考峰值均有范围检查。旧 SDR
  上传接口继续使用 203 nit／1000 nit 默认值。
- HLG 采用 BT.2100-3 表 5／注 5f 的亮度 OOTF；超过 2000 nit 使用扩展 gamma
  公式。工作空间参考黑位为零，实际显示器黑位与最终呈现仍由后续输出链路处理。
- 新增无需 GL 上下文／像素映射的视频色彩元数据查询。Go 用可选
  `VideoColorMetadata`／`VideoExtendedUploader` 接通，不改变原有帧接口。
- Ability C／Go 新增指定显示器的色彩能力快照，复制并释放原生数组，区分缺失
  元数据与明确空列表；断开的显示器、错误 ID、畸形数组均报错。核对官方源码确认
  原生 `DM_ColorSpace` 的编号不同于 ArkTS 和 NativeBuffer：BT2020_PQ 为 3、
  DISPLAY_P3 为 9、SRGB 为 10，不能直接混用。该查询不表示 EGL 窗口已支持 HDR。

验证：C ASAN／UBSAN、三个 OHOS 架构 SDK 语法检查、Go 根模块 race／vet 均通过。
ANGLE GLES 使用真实浮点帧缓冲验证 90 组颜色组合，覆盖 PQ／HLG、宽色域、透明度、
有符号范围、参考白及 HLG 峰值边界；同时执行真实 C 上传代码，检查非默认 sampler、
活动纹理单元、读写帧缓冲、viewport、颜色掩码及开关状态恢复，以及错误路径释放。
导入和 external sampler 使用仅测试的 2D 替身，不能替代 OHOS allocator／设备验收。

arm64 integration 原生编译／链接通过，原生库 SHA-256：
`b3c6f7b09c72d230e651de1646ab024f738efbb497b267d4f4ba46d59e3a922a`。
构建时 HEAD 与工作树摘要单独保留。未另起 HAP 打包／安装轮次；此前签名阻塞不变。
MyGo／Viva 框架本阶段未修改，Ability 原有 14 个 BuildProfile.ets 的哈希保持不变。

接下来仍须完成窗口缓冲格式与颜色元数据协商、MyGo 浮点中间纹理／效果链路、
直接采样的 HDR 输出、最终显示转换、SDR 回退和新包真机／模拟器验收。
此前列出的其他能力缺口继续保留，不能以新增底层接口替代完整适配结果。

## 追加补齐：MyGo 浮点场景与 P3／PQ 呈现（2026-11-16）

本阶段实现已提交到 MyGo main `344a1380`，证据见
[本阶段验证](validation-mygo-wide-20261116.json)。这是可供宿主使用的渲染器；
**鸿蒙窗口格式／色彩协商及适配器选择仍待接通，不能算设备 HDR 已完成。**

- 新增可选 `gles.NewColor`，以扩展 sRGB／RGBA16F 保存主画布、嵌套画布、图片模糊、
  背景采样与效果。Oklab 渐变保留负分量和超过 1 的分量，GLSL 效果获得宽色域标志，
  glass 使用宽色域 tint；最终呈现阶段才转换至 Display P3 或 BT.2020 PQ。
- 直接解码纹理采样保留 HDR；模糊和 shader 的 sampler2D 输入按需生成浮点纹理。
  转换先预乘再插值，避免透明边缘偏色。参考白及 HLG 峰值有范围检查。
- 原生导入失败时，宽色域模式要求 `SetExtendedVideoUpload` 填充浮点纹理；失败会
  返回错误并使场景／画布缓存失效，不能静默使用 SDR 恢复像素。宿主可明确切回 SDR。
- 输出要求与实际帧缓冲匹配：扩展 sRGB 使用浮点目标，PQ 至少 10-bit RGB；拒绝
  8-bit HDR 或会重复编码的 sRGB attachment。显示器支持与窗口元数据必须由宿主确认。

真实 ANGLE GLES 检查通过：135 组视频颜色／路径组合、12 种方向、159 次 owned
导入／释放；原有 SDR 的 52 次导入／释放和 24 次按需转换也通过。另覆盖 CPU 对照的
P3／PQ 转换、真正的 10-bit 目标、透明度、Oklab、缓存失效、尺寸变化、帧缓冲恢复及
失败重试。external sampler／解码器导入采用测试专用 2D 替身，不证明鸿蒙驱动行为。

MyGo 三平台 build／vet、production／wasm vet，以及 custom backend／GPU／scene／
audio 检查以及带 custom backend tag 的适配器 race／vet 通过。默认应用体积不变：macOS counter-native 9,970,226、hello 9,765,058；
Linux counter-native 10,137,863、hello 9,789,703 bytes。Linux native 的依赖边变化来自
辅助函数内联和方法元数据，未引入自定义颜色渲染器；其余三个依赖图无变化。

完整框架测试未全部通过：更新器测试原有 transport 强制断言已用虚拟时钟／管道测试
修正（`e610a422`），根模块与 netproxy 重测通过；locale 导致的 CLI 校验失败在 C locale
下重测通过。Xcode 资源编译、Cargo target-dir 行为及 CLI 整套 3 分钟超时仍保留失败
记录，不作全套通过声明。最后一次颜色检查包含失败上传不能被嵌套画布缓存遮蔽的回归。

arm64 integration 原生编译／链接通过，库 SHA-256：
`429b1e5dcfea2ab0425ff9769e3c6a9b9f1a556a2945290c616d57c2150f2fe7`。
构建时 HEAD 和源文件摘要保存在机器记录；未另起 HAP 打包／安装，签名及设备回归
阻塞保持独立记录。Ability 原有 14 个 BuildProfile.ets 的哈希不变。

## 追加补齐：鸿蒙窗口色彩协商与 MyGo 输出接线（2026-11-16）

本阶段证据见[窗口色彩验证](validation-window-color-20261116.json)，日志及原生库保存在
`build/window-color-20261116/`。窗口与渲染器的源码链路已接通，**真实 HDR 显示仍待新包验收**。

- Ability C 新增 `NativeWindowSetColorSpace`，设置 sRGB／Display P3／BT.2020 PQ 的
  NativeWindow 色彩标记及 HDR 类型；切回 SDR／P3 时清除旧 HDR 标记，原生错误原样返回。
- Ability Go 按请求选择普通、浮点或 10-bit EGL 配置，校验真实默认帧缓冲的 RGB 位数
  和线性 attachment，避免 8-bit 冒充 HDR 或重复编码。优先使用无配置上下文；不支持时
  保留独立格式上下文，MyGo 在原上下文释放资源后再创建新渲染器。
- MyGo 适配器在获取 GL lease 前查询窗口所在显示器和视频元数据。显示器能力未知或
  断开时使用 SDR；HDR 视频要求 PQ／HDR10 支持，不能仅因屏幕支持 P3 就直接裁掉高光。
  配置失败和宽色域绘制失败均明确重画 SDR，失败帧不提交；原生配置失败缓存随跨屏、
  显示器／配置变化、前台恢复及 surface 事件失效。视频浮点上传保留 owned frame lease。
- MyGo `ColorRenderer.Capture` 在独立 RGBA8 目标生成 SDR RGBA 截图，保持窗口格式、
  输出配置及读写 framebuffer 绑定；截图后使保留场景失效，下一帧恢复原 HDR 输出。

验证：C helper／实际 EGL 状态机的 ASAN+UBSAN、C core ASAN、三架构 SDK 语法检查通过；
Go 根模块及两个适配器 race／vet 通过。新增检查覆盖共享／独立上下文、浮点到 10-bit
回退、错误精度／编码拒绝、多窗口、旧上下文释放、跨屏缓存、HDR 视频选择、失败重试
和不改变窗口的截图。ANGLE 使用真实浮点目标验证连续 SDR 截图及 HDR 恢复；原有
135 组宽色彩组合、12 种方向及 SDR 的 52 次导入／释放回归通过。

MyGo 三平台 build／vet、production／wasm vet、custom backend／GPU／scene／audio 检查通过。
首次三平台构建因内置磁盘临时目录空间不足失败，移至本轮 PSSD 临时目录后重跑通过，
失败日志保留。默认 macOS counter-native 为 9,970,226 bytes，hello 为 9,765,058 bytes，
修改前后相同。全框架套件此前的 Xcode、Cargo 与 CLI 超时记录未被这些检查替代。

arm64 integration 原生编译／链接通过，SHA-256：
`32ada408f43472f8e034941374f2d300a5aafcaa4d3999c03dbc31bd6a3bc71f`。
构建时 HEAD／工作树摘要单独保留；后续文档提交不改变该产物身份。Ability 原有 14 个
BuildProfile.ets 哈希全部保持不变，PR #128 未合并。项目签名配置仍为空，未重试未签名
包安装，未启动 HAP 包矩阵；宿主替身和 ANGLE 不能证明鸿蒙 compositor、allocator 或
设备 EGL 扩展行为。其他能力缺口仍按前文保留。


## 追加补齐：社交通信通知与托盘支持检测（2026-11-16）

验证见 [通知与托盘记录](validation-notification-tray-20261116.json)。

- Ability 新增 `show-social`，复用具名 `ShowAvatarRequest`；头像可为空，设置
  `SOCIAL_COMMUNICATION` 槽位，保留分组、静默标记、图片和响应动作。旧 show action
  的分类行为不变。C facade 由 Rust AST 重新生成，120 秒交互期限保持一致。
- MyGo 的初始接线按 `Sender != nil` 选择该 action；后续复核公开框架约定后已修正为
  ID 与头像均存在，具体见下一节。系统联系人和会话身份仍未提供，不能把分类当成 Sender ID 适配。
- Ability 的托盘 add／add-items 在 API 26 支持查询可用时先检查当前设备状态。查询
  不支持、失败或会话中途销毁时，不分配图标、不注册回调、不发起添加；旧系统没有
  查询接口时保持原有调用路径。

17 项实际插件宿主回归通过，覆盖旧 action、可空头像、分类与静默并存、发布失败资源
释放、授权／支持查询期间会话结束及旧系统兼容。C 生成结果校验与插件 ASAN、Go 根模块
及两个适配器 race／vet、Ability cargo check、三架构 Clippy、ArkTS lint／编译与 prek
通过。Rust 宿主单测因 macOS 缺少 `deviceinfo_ndk.z` 未能链接，不能宣称单测运行通过。

arm64 integration 原生库 SHA-256：
`d5a310073b06e94d3f031f14a298932f2b3ff0256fb4c0adf5d9026ea7fec177`。
Ability 改动追加到 PR #128，未合并；原有 14 个 BuildProfile.ets 全部保持原字节。
真机仍在线，签名配置仍为空；本轮仅编译 ArkTS／原生库，没有新 HAP 打包或运行验收。
其他能力边界继续保留，不能据本轮结果宣称全量对齐。


## 通知呈现与 Sender 约定修正（2026-11-16）

最新结果见 [通知呈现验证](validation-notification-presentation-20261116.json)。本节替代上一阶段
按 Sender 指针存在判断分类的接线，保留原阶段的构建和失败记录。

- MyGo 的公开约定要求 Sender 的 ID 和 Avatar 都非空才应用发送者呈现；缺少其中任意
  一项时保持普通通知。Name 为空使用通知 Title。适配器现在按这一约定选择社交通信分类
  和头像；Ability 的直接 `show-social` action 本身仍允许空头像。
- `additionalText` 不在通知中心显示。Ability 现在把发送者姓名放进可见正文；姓名已经
  等于标题时不重复显示。请求里的标题、正文信息都保留。
- 附图使用公开的 `NotificationPictureContent`，不依赖设备对 largeIcon 的显示策略。
  解码为 RGBA8888、最长边 512 像素，保持宽高比且不放大小图，像素字节数小于 2 MiB。
  发布失败或解码期间会话销毁时释放资源，不发布迟到通知。

23 项插件宿主回归、MyGo 适配器 race／vet、ArkTS lint／真实 CompileArkTS、arm64 原生
编译链接与提交 hooks 通过。C ABI、Rust 契约未再改动，沿用上一阶段校验；Rust 宿主测试
的链接限制继续保留。原生库 SHA-256：
`be41b2bc3945f3df32a02f9b394e4bedb7c375ae95a2f24dae1ac87ca29b47f6`。
原有 14 个 BuildProfile.ets 不变，Ability PR #128 未合并，签名／设备回归仍未完成。


## 追加补齐：嵌入式 WebView 点击通知（2026-11-16）

本阶段证据见 [WebView 输入验证](validation-webview-pointer-20261116.json)。

- Ability 新增独立的 `set-pointer-events`／`PointerEventsRequest`，保持 create 和旧
  CallbackOptions ABI。`pointer-down` 使用具名 `PointerEvent`，携带控制器代次、组件内
  vp 坐标、鼠标按钮及 Shift／Ctrl／Alt。鼠标转发的 touch 不重复通知；触屏仅报告首指
  按下；不拦截 ArkWeb 默认输入。关闭订阅、移除或替换视图、会话销毁后停止通知。
- C facade 从 Rust AST 重新生成，反向事件沿用控制器代次保护。Go 在原生回调内复制
  值，交给串行执行器；MyGo 转为父 surface 的 `WebViewPress`，将局部坐标加上视图
  placement 偏移。即使子页面无 handler，父 surface 仍收到点击通知；整窗口页面、
  隐藏视图及关闭后的迟到事件不产生嵌入式点击。订阅失败会清理已创建的视图。
- 公共 ArkUI 指针回调只提供 Shift／Ctrl／Alt，不能承诺 Super 修饰键。此次补齐不
  包含 `WebViewTabOut`、`WebViewKey`，跨源 iframe／封闭 shadow tree 的完整焦点
  进入也仍需处理。

28 项实际 ArkTS helper／插件宿主回归、C 插件生成校验／ASAN（150 action、33 event）、
Go 根模块及两个适配器 race／vet、Ability cargo check、三个 OHOS 架构 Clippy、ArkTS
lint／CompileArkTS、prek 和 arm64 集成原生链接通过。首次 ArkTS 编译发现构造器
参数属性不受支持，已集中改为显式字段并重测通过，原始失败日志保留。Rust 宿主单测
仍因 macOS 无 `deviceinfo_ndk.z` 链接失败，不能宣称运行通过。

原生库 SHA-256：`37a344cb3c5e84d43f2135756e413bfa7591cc5d193c2c661b691d5be2e8e8a6`。
源码构建身份及日志哈希保存在机器记录；没有新 HAP 打包或真机／模拟器运行。已选手机
在线，但签名配置仍为空。Ability 原有 14 个 BuildProfile.ets 全部保持原字节，改动
追加到 PR #128；Ability C／Go 提交到 main。其余能力缺口继续保留。

## 追加补齐：原生键盘路径与模拟器运行修复（2026-11-16）

本阶段见 [运行修复记录](validation-runtime-repair-20261116.json)。使用本机 DevEco
`127.0.0.1:16110`（arm64、2in1、OpenHarmony 7.0.0.105），新 HAP 已安装启动；
**初始化探针通过，但 MyGo 视频画面仍黑屏，完整代表包运行门槛尚未通过。**

- Ability 新增 `create-with-native-keyboard`，供没有 MainPage 合成按键分发器的自定义
  宿主保留原生浏览器键盘事件；旧 create 的合成行为不变。C facade 由契约生成，
  Go 已改走新路径。32 项实际插件／helper 宿主检查通过，真实键盘交互仍待验收。
- DefaultXComponent 的插件根 FrameNode 跟随容器尺寸，解决组件几何返回零。
  示例声明并通过 permission 插件申请剪贴板读取权限，PNG 读写探针随后通过。
- Go 的 Set-Cookie 转换补上传递 Expires；覆盖持久化、时区、MaxAge／删除和会话
  Cookie 回归。新 HAP 的属性、到期时间及路径边界检查通过。
- C 视频在首帧时补读异步准备后的轨道颜色信息，每帧持有独立快照，关闭播放器后
  仍可读取。原生缓冲区颜色元数据不可用时使用已识别的源属性；未知格式继续拒绝。
  模拟器成功映射 RGBA 却返回零平面描述时，使用原生字节步长；YUV 不猜测布局。

最终本阶段代表包 `build/runtime-repair-20261116/representative-5/integration-arm64.hap`，
SHA-256 `6cbcdf07152afc00efd8476bbb03b2ef8887714914de76106025da1df810db59`；
原生库 `ecae3f296496fc1d697e3d52370b52b590985d2697897d0383f132c5bb018bb7`。
各次源树、包哈希、失败日志和截图均保留，不覆盖前次证据。

初始化实际报告 `mainline-native=1 video-native=1`，包括内存／文件视频、暂停跳转、
循环、关闭后保留帧等 CPU 像素检查。MyGo 点击计数增加，缩小／恢复组件生成代次
正常变化；同一 integration HAP 切到 Viva 后初始化成功。这不代表所有独立示例
HAP 已验收，当前 integration HAP 未链接 Ability 模式。

**新发现的未通过项：** MyGo 可见视频区域保持黑色，暂停跳转至 1500 ms 后仍为黑色，
尽管 ready、尺寸、进度和 CPU 解码探针正常。GLES 导入／采样／呈现链路需继续定位，
不能依据 `video-native=1` 宣称视频显示或 HDR 通过。未展开其他包矩阵；所选手机
仍在线，但有效调试签名未配置。Ability 改动进入 PR #128，未合并；C／Go 发往 main。


## 阶段缺口复核与 GPU 设备诊断（2026-11-16）

本次重新核对各仓库远端 main，版本与 source-pins.json 一致；Ability 的补齐仍在
[PR #128](https://github.com/harmony-contrib/openharmony-ability/pull/128)，没有合入 main。
本轮 C／Go／MyGo 视频候选尚未提交，不应算入主线已完成项。

[本轮设备证据](validation-gpu-video-20261116.json) 保留代表包、输入摘要、检查及失败。
新增探针比较同一个 owned decoder frame 的 CPU、GPU upload、external texture 和
texelFetch 像素，并检查非均匀颜色写入掩码的恢复。整数状态查询修复后，画布颜色及
探针恢复正常；Pause 在 Seek 之前执行后，文件／内存视频的暂停跳转探针通过。

但简单 GPU 探针通过不能证明 MyGo 场景正确：代表包 9 改用纹理单元 0 后显示了字形
图集；代表包 10 清除该单元的 2D 绑定后仍显示黑色。暂停蓝帧／红帧也未通过可见
画面检查，尽管 native import 成功、无 GL 错误且没有走上传回退。代表包门槛仍失败，
没有展开其他示例或架构包。根因仍须继续定位，不能称直接采样已经设备验收完成。

当前未完成项按性质区分：

- 具体运行缺陷：MyGo GPU 视频可见画面。
- 输入语义缺失：WebViewTabOut、WebViewKey、跨源 iframe／封闭 Shadow DOM 的完整焦点边界；Super 指针修饰键也没有等价回传。
- WebView 存储语义缺失：独立 DataStore，以及完整／选择性 SiteData 删除。已有默认 Cookie 和资源缓存／JS 存储／HTTP 认证清理原语不等于全量删除。
- 系统偏好／桌面语义缺失：高对比度偏好读取，完整托盘多实例／菜单层级／禁用项／快捷键／标题／bounds，任意文字角标、任务栏进度、保存框 checkbox、自启动参数、concealed 剪贴板、强制取消原生拖放、通知联系人／会话身份、网络级 response drain 背压。
- 已接线待验收：HDR 真实显示、键盘／跨应用／多屏等交互；三套 HAP 示例的模拟器与真机回归。手机在线但有效签名仍缺失。
- 主线发布差异：Ability PR #128 尚未合入，依赖它的实现不能宣称已经全部落到各仓库 main。

这些条目没有一概归为系统不支持；需区分普通应用权限、设备类别、公开 SDK 契约与
适配实现问题。已有宿主检查和三平台 build／vet 通过，默认两个示例体积未增加，
仍不能替代上述运行验收。

## MyGo 视频黑屏修复与新包回归（2026-11-16）

本节更新上节的视频状态；其他未完成能力继续保留。完整证据见
[GPU 视频验收记录](validation-gpu-video-20261116.json)。

- Ability C main `acf510f1`：以整数数组查询并恢复颜色写入掩码，修复模拟器上的
  `glGetBooleanv` 数组状态恢复问题。非均匀掩码、实际 C 上传及宿主 GLES 检查通过。
- Ability Go main `28f9ba8c`：合并的 Pause／Seek 先暂停后跳转；新增仅验收构建使用的
  owned-frame CPU／GPU 对照探针，检查 external texture、texelFetch、UploadGL、状态
  恢复及播放器关闭后保留帧。临时采样器矩阵和适配器计数代码均已移除。
- MyGo main `87afb020`：external sampler 使用独立的纹理单元 0，mask atlas 移至
  单元 11，保存并恢复关联绑定；视频片段着色器只包含片段阶段源码，排除未使用的
  顶点及 backdrop pass 入口。裁剪、旋转、透明度、效果与 HDR 数学保留。

定位证据：代表包 19 的同一实际 decoder texture 在简单探针中正确返回红色，而完整
场景仍黑屏。代表包 21 的固定颜色正常，但简单／完整视频采样都黑；代表包 22／23
进一步发现，未启用条件块或注释中的额外 `main` 会使模拟器的 external shader
处理异常，最小探针报告非预期的 GLSL 450 版本错误。只移动声明无效，排除不相关
阶段后完整场景恢复。上述结论限定于已测模拟器，不能泛化为系统没有视频能力。

清理后的代表包：

- `build/gpu-video-20261116/representative-24/integration-arm64.hap`
- SHA-256：`0815c01030cf6191e41ed06608bb071995bead380fe9a98a0e247a418e2a1071`
- 环境：DevEco `127.0.0.1:16110`、arm64 2in1、OpenHarmony 7.0.0.105。
- 初始化实际报告 `mainline-native=1 video-native=1 video-gpu=1`；可见视频播放、暂停
  跳转蓝／红帧通过，中心像素分别为 RGBA `(0,0,255,255)`／`(254,0,0,255)`。
- 缩小／恢复、detach／reattach 后仍保持红帧；关闭恢复普通界面，重开再次显示视频。
  同包 Viva 模式的初始化和可见界面也通过。这不是三套独立 HAP 的全部回归。

Go 根模块及两个适配器 race／vet、MyGo 三平台 build／vet、production／wasm vet
共 16 项检查退出码均为 0。非缓存 custom backend／GPU／scene／audio 检查通过，
包含宿主 ANGLE 的视频／宽色域回归。默认 counter-native 仍为 9,970,226 bytes、
hello 仍为 9,765,058 bytes。模块 stat-cache 的内置磁盘空间警告保留在日志中。
这次没有重跑完整框架套件，先前的 Xcode／Cargo／CLI 限制也不以这些检查替代。

**当前状态：模拟器的 SDR 视频显示缺陷已修复并进入主线。** HDR 真实显示、WebView
输入／焦点与数据隔离／清理、其余桌面及服务语义、三套独立示例及已选真机回归仍未
完成。真机有效签名仍缺失，Ability PR #128 未合并；14 个原有 BuildProfile.ets 的
哈希均保持不变。保留包记录其真实构建时的 HEAD／工作树摘要，后续提交、gofmt 和
依赖 pin 更新不会被冒充为另一个新包的运行证据。

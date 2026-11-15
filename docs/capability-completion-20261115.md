# Viva／MyGo 能力补齐，2026-11-15

> 当前后续实现与代表包验收状态见 [后续补齐记录](capability-followup-20261115.md)。
> 本文保留前一阶段结果；其中旧容量、PAC 和视频限制已按后续记录更新。

本次基于已同步的各仓库 main，扩展 Ability／Ability C，再由 Ability Go 适配。
Viva 与 MyGo core 本轮无需新增平台代码，提交固定在 [source-pins.json](source-pins.json)。
上一轮视频及主线合并的记录归档于 [视频阶段记录](mainline-alignment-video-20261115.md)。
**已实现和宿主验证不等于真机验收完成**；运行状态及产物身份以
[本轮机器记录](validation-completion-20261115.json) 为准。

## 已补齐

| 能力 | 实现 |
| --- | --- |
| WebView 自定义协议 | Ability C 提供可复用 stream facade，支持方法、重复请求／响应头、POST 等请求体、分块回复、取消与结束；Go 负责 owned copy 与 context，MyGo Responder 直接写出，不再累积完整响应。Viva 保持其原有返回完整响应的接口。 |
| 自定义拖放 | UDMF 原生自定义二进制格式及 HTML；事件深拷贝零字节数据和自定义 item 索引；发起拖放使用实际窗口节点，同应用跨窗口继续保留 lazy provider 和原始 item。 |
| 系统 PAC | Ability 通过系统配置解析目标 HTTP(S) URL；Go 保留首条指令语义，支持 DIRECT／HTTP(S)／SOCKS5，不将空值、未知指令和错误当成直连。 |
| 系统鼠标 | Ability C 获取显示器 ID 及鼠标位置；MyGo 不再以最近一次应用内事件伪装系统位置，无法读取时记录错误。 |
| 光标 | MyGo Alias／ContextMenu 使用原创 RGBA 光标，按窗口缩放，缓存重复设置；从自定义切回预设、隐藏后恢复和错误重试已测试。Viva 自定义光标也正确携带窗口 ID。 |
| 数字角标 | Ability notification 新增 set-badge；两个适配器支持非负整数与清空，非数字文字明确拒绝。 |
| 首选语言 | Ability 返回系统完整首选列表；Viva 保留顺序，失败时保留原配置语言并记录错误。 |
| 通知头像／静音 | 新 ShowAvatarRequest／show-with-avatar 保留原 ABI；头像映射 smallIcon，原大图保持；silent 在 API 23+ 显式禁用声音和振动，较旧系统返回错误。 |
| 菜单 | 弹出／菜单栏图片正确解码，旧 PixelMap 释放；MyGo subtitle 使用通用标题拼接；状态栏支持顶层分隔分组、图标和选中态。 |
| WebView 焦点 | 接通既有原生 focus action；TabInto 按 tabindex／可见性选择首尾元素，排除 disabled／inert。 |
| 默认 Cookie 存储 | 新具名 default-cookies／default-set-cookie／default-clear-cookies action，无需已有 WebView；MyGo 默认存储直接使用系统 CookieManager，旧平台可回退控制器接口。 |
| 显式能力边界 | startup 参数、保存框 checkbox、任意文字角标、任务栏进度及不完整的 All 浏览数据清理不再假成功。 |

新增 N-API 契约成对实现于 Rust／ArkTS，C facade 从 AST 重新生成：23 插件、
223 对象、143 action、32 事件。C 存储整数 token 或 C-owned 数据，不缓存 Go 指针。
框架 core 保持通用接口，不引入 OHOS 依赖。

## 仍有限制

这些项不能据现有实现宣称完全等价；公开 SDK 未提供等价能力的部分明确返回不支持。

| 项目 | 当前边界 |
| --- | --- |
| 真机验收 | 已选手机 ALN-AL00、API 26、目标 `2LQ0223A26006180`；`dev.ability.go.examples` 的 HarmonyOS 设备调试签名未配置。没有运行通过记录。 |
| WebView 数据仓库 | 默认 Cookie 可用；无独立命名 profile／DataStore。选择性缓存／ServiceWorker／CacheStorage／HSTS／媒体密钥删除语义不完整，因此只承诺 Cookies，All 也明确不支持。 |
| 协议容量及流控 | 请求上传原生容量总计 64 MiB、最多 32 个活跃请求，重复头上限 1024 项／1 MiB。响应本层分块写出不整包缓冲；SDK 无 drain 通知，不能承诺网络级背压。重复响应头的真机行为仍待验收。 |
| PAC 故障切换 | Go 的单代理 URL hook 只能表达首选指令，不能自动尝试后续代理。PAC 为系统配置，不下载执行任意应用提供脚本。 |
| 鼠标与焦点 | 物理鼠标、系统焦点权限限制；多显示器虚拟桌面原点及跨源 iframe／封闭 shadow tree 的完整 Tab 遍历不能保证。 |
| 原生拖放取消 | CancelDataDrag 退休应用回调并保留原生 source guard，等待真实 DragEnd；未找到公开的强制结束原生手势接口。传统文本／文件摘要仍会聚合，自定义格式保留 record 分组。 |
| 桌面状态栏 | HMS 平台每应用单 item、两级菜单；无禁用项／更深层级／子菜单分隔符／完整快捷键绑定／文字标题／bounds 的对等接口。快捷键文字只是提示。手机不具备 PC 状态栏能力。 |
| 系统外观与通知 | 任意文字角标、任务栏进度、通知 sender ID／系统会话分类没有对应接口；姓名／头像仅为展示。实际通知和角标仍受系统授权及用户设置影响。 |
| 文件对话框／启动项 | SDK 保存框无内嵌 checkbox；不以第二个对话框冒充。自启动按 bundle／Ability 身份，无法传入任意桌面启动参数。 |
| 保密剪贴板 | local-only 不等于 concealed／禁止历史，concealed 请求保持不支持。 |
| 视频 | 已有 CPU RGBA8 播放链路；HDR／10-bit 保真及 GPU 零复制未实现，不能将转换后的 8-bit 帧当成等价能力。 |

## 验证与命令

本轮日志根目录 `build/capability-completion-20261115/`；C 日志位于 Ability C 的
`build/completion-*.log`。原始失败日志保留，最终成功记录另存，不覆盖失败证据。

| 检查 | 结果 |
| --- | --- |
| Go 根模块／MyGo custom／Viva race，相关 vet，MyGo 默认模块测试 | 通过；含协议上传／大响应／取消、自定义二进制拖放、默认 Cookie、PAC 错误、菜单及光标恢复 |
| C core／生成插件 ASAN，stream ASAN/UBSAN | 通过；含借用转 owned copy、内嵌零字节、重复释放保护及晚到回调 |
| C generated --check、full／trimmed／core-only arm64 | 通过，验证新增依赖仅属于选定插件 |
| Ability oxk／三个 OHOS 架构 Clippy／prek | 通过；保留用户原有的 14 个 BuildProfile.ets，不纳入提交 |
| Rust 三个插件 macOS 单测 | 未通过链接：OHOS 依赖要求 deviceinfo_ndk.z 等系统库；不能计为运行通过，OHOS all-targets Clippy 已检查测试代码 |
| integration arm64 native | 已编译；最终文件身份见机器记录 |
| 首个新 HAP | 构建／安装证据见下；运行门槛未通过前不展开其他示例或架构 HAP |
| developer-shell 视频探针 | 编译和传送成功，手机 shell 执行 Permission denied；HDC 返回 0 仅表示传输完成，运行未通过 |

MyGo 框架完整测试历史上仍受 Xcode 26 要求和其他套件超时影响，本轮没有声称全套测试通过。
本轮使用 go-patch Go 1.27.3、DevEco Studio 26.0.0／OpenHarmony API 26、HAP compatibility 20。

```sh
export OHOS_GO_ROOT=/path/to/packaged/go-patch
export DEVECO_STUDIO_HOME=/Applications/DevEco-Studio.app/Contents
export ABILITY_C_ROOT=/Volumes/PSSD/code/go/openharmony-ability-c
export ABILITY_ARKTS_ROOT=/Volumes/PSSD/code/southorange/openharmony-ability
export GOMAXPROCS=4 GOTOOLCHAIN=local LC_ALL=C LANG=C
python3 scripts/build-native.py --example integration --arch arm64
python3 scripts/build-hap.py
# 本地签名准备完成后，仍先复验此代表包：
python3 scripts/build-hap.py --signed --target 2LQ0223A26006180
```

签名可用后需要先完成本代表包的启动、视频文件／内存红蓝帧、暂停跳转、循环及关闭探针，
再逐项回归 POST／重复头／大响应／取消、跨应用二进制拖放、无 WebView 的 Cookie 操作、
PAC／数字角标／头像及静音、菜单图标／鼠标与光标；其中 PC 专属能力需匹配设备。
代表包通过后再展开其余示例；不能把宿主测试或旧包运行代替这个门槛。

## 代表包证据

首次尝试在 ArkTS 编译阶段发现通知显式类型、Buffer 拷贝以及两个菜单 startIcon 类型错误，
已集中修复。第二次尝试生成本轮首个成功打包的 HAP：

- 路径：`build/capability-completion-20261115/representative-2/integration-arm64.hap`
- HAP SHA-256：`495e3c5ac30a0477872f21780e023f7ea597e5542f5e44e486ef6c074de15058`
- 原生库 SHA-256：`60a0bd6698a23478ccbaca9dced701baaefb9e08110ffa006a02ea657c0ef851`
- 真机安装：`9568320: no signature file`；未进入启动或功能回归。

日志、命令、构建时 HEAD／工作树摘要保留在机器记录和 representative-2 目录。
后续文档／提交信息的更新不会被冒充为新的运行证据。

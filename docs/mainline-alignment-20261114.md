# Viva / MyGo 主线对齐

审计基准：Viva upstream `134a178057428cf12a47184ea97fa6a2f76965ef`，MyGo upstream `203930fb2d43b2fc533919e9d9d349a28ea59f17`（2026-11-15 本轮最终抓取）；在各 fork 的 main 保留通用 custom backend 后合入。Ability 基准 `505956fdf88aa74fbfda099b23edf545c7281579`，Ability C 基准 `b45f8d7c1e9f6bd6fe96fa4d4c7c4e7d7f7e65f8`。最终依赖版本见 source-pins.json。

## 本轮修复

- Viva 原低层 ui 包迁移到 gfx，高层示例迁移到新版 ui；自定义后端支持新剪贴板、全局快捷键及 capabilities 分派。已选后端优先于进程内测试 Driver。
- MyGo 更新 tray/hotkey/clipboard/window 契约，导出新增可选平台类型，防止 custom backend 链入本机 Linux、文字和视频实现。
- WebView 新增显式视口、clip 和扣除 covers 后的输入区域，保留页面布局尺寸；MyGo 创建时带实际窗口 ID。
- Cookie 查询保留属性并按 URL 的 domain/path/secure 过滤；设置保留 SameSite/过期。Cookies-only 清理使用专门 action；其他局部清理无法实现时返回 unsupported，避免扩大删除范围。
- PDF 传入纸张尺寸、横向、边距及背景参数。
- 提示框使用指定窗口中的实际 ArkUI Checkbox，并返回最终状态；不再把 checkbox label 当作 detail 文本。
- 通知连接图片、静默槽位、分组和发件人显示名，点击经配置 scheme 解析为 MyGo NotificationClicked；撤销全部涵盖以前启动的通知。
- Ability C 原生剪贴板使用 PixelMap PNG 转换和 UDS 文件 URI 记录；Go 将多 URI 展开为独立记录。读写错误直接返回。
- Viva 斜体度量使用对应字体并独立缓存；等宽字体从原生度量获得 cell；渲染使用新版 baseline。屏幕阅读器启用不再被当作高对比度。
- Viva proxy 与 MyGo netproxy 的系统代理读取使用 Ability C 的 NetManager 原生接口，保留环境覆盖，应用排除规则；未执行的 PAC 策略明确报错。
- 系统休眠使用 API 23+ idle running lock，独立租约、强制休眠和销毁释放；与屏幕常亮区分，Viva 与 MyGo 共用具名契约。
- 文件选择器与剪贴板的 bundle URI 通过 SDK 转换为路径，不剥掉 authority 猜测沙箱路径。剪贴板读取错误直接返回，并合并相同 MIME 表示。
- HAP 从 ABILITY_ARKTS_ROOT 复制源码快照，记录路径、提交和摘要；避免构建旧 checkout 或改写源库 BuildProfile。

## 尚不能称为完整适配的边界

| 项目 | 当前行为 |
|---|---|
| MyGo 原生视频 | custom backend 不会误启 Linux GStreamer；尚缺 OHOS 视频 engine，返回 ErrUnsupported |
| WebView 独立 DataStore | 普通 ArkWeb 存储按进程共享；独立命名 store 尚未实现 |
| 选择性浏览数据删除 | 支持仅 cookies 和全部；其他部分集合显式 unsupported |
| 系统拖放 | 原生文本/文件；自定义格式只在本应用内保留；取消应用回调不代表立即取消系统拖影 |
| 保密剪贴板 | concealed 写入明确 unsupported，不能用 local-only 冒充历史隐藏 |
| 通知 | 系统偏好决定最终提醒；发件人身份/头像与通讯通知语义未模拟 |
| 桌面专属功能 | 文件选择器内嵌 checkbox、全局鼠标位置、任务栏进度等没有对应实现；Viva 进度按其契约接受无展示操作 |
| 能力声明 | 接口存在只能说明接线，不能替代权限、设备配置或真实交互验收 |

## 验证

本轮仅选择用户指定的本机 DevEco 模拟器。构建成功、宿主测试、历史设备结果与新包运行结果分别记录。
本地完整日志根目录为 `build/mainline-alignment-20261114/`（下称 `$EVIDENCE`）。**本轮运行验收未通过，也未安装或运行新 HAP。**

### 源码和宿主校验

| 检查 | 结果与证据 |
|---|---|
| Ability Go 根模块、两适配器 race / vet | 通过；`final-root.log`、`final-adapters-mygo.log`、`final-adapters-viva.log` |
| Viva 最新主线 app / gfx / ui、自定义 backend 及新增 proxy | 通过；`viva-latest.log`、`viva-sleep-lifecycle.log` |
| MyGo editor / richtext / Markdown 主线增量 | 通过；`mygo-latest.log` |
| MyGo 系统代理默认 / custom backend race 及跨平台 vet | 通过；`mygo-proxy.log`、`mygo-proxy-build-vet.log` |
| MyGo Linux / Windows 构建、默认 / Linux / Windows / production / wasm vet | 通过；`mygo-vet-*.log`；wasm 按仓库要求排除 CLI |
| Ability Rust / ArkTS | 全仓 lint（含三个 OHOS 架构 clippy）及格式检查通过；`ability-lint-latest.log`、`ability-prek-final.log`；最新 ArkTS 已通过下述 HAP 编译 |
| Ability C | core ASAN 和插件 ASAN 通过；插件覆盖 215 models、136 actions、32 events；`c-plugins-final-asan.log` |
| 原生扩展 | 新增文件 URI / proxy 通过 SDK 编译；最终含 MyGo proxy 的集成库成功链接，见 `native-integration-6.log` |

原生 PixelMap、FileUri、NetManager 和 running lock 的实际平台对象不在宿主 ASAN 覆盖内。
MyGo 完整 `go test ./...` **未全绿**：`TestAssetCatalog` 要求 Xcode 26，本机为 Xcode 16.2；同一错误在干净上游快照复现（`mygo-upstream-icon.log`）。另外 cmd/mygo、metal、nativegen、ui 出现套件超时，尚不能归因为上游问题。原来的 locale 导致 Perl/checksum 失败在 `LC_ALL=C LANG=C` 后针对性验证通过；未延长测试时间限制掩盖超时。Ability Rust 宿主单测链接缺少 OHOS `deviceinfo_ndk.z`，不能记为运行通过。

### 代表产物

两个包均为 integration / arm64-v8a，使用 go-patch Go 1.27.3、DevEco Studio 26.0.0 所带 API 26 SDK。补丁版本见 [source-pins.json](source-pins.json)。

| 顺序 | 保留路径（相对 `$EVIDENCE`） | HAP SHA-256 |
|---|---|---|
| 首个成功包 | `representative-integration-1/integration-arm64.hap` | `bd6c84b6c7d79315b45aac6871f00670589fc62de14b04e8fd636b925ba55b72` |
| 汇总修复后的包 | `representative-integration-2/integration-arm64.hap` | `57373991adc48deed5b6a1199af4e0567781b660f86beb798345ffb0bab48ab9` |

各目录保留 `artifact.json`、`native-build.json`、`hap.log`。第二包 native SHA-256 为 `dcae5d5f3a55e05b80c0bdfcbfb6df064a36b0811edd53f01a90ad2918167200`。构建发生在部分提交落地之前，因此 manifest 中的 HEAD 加工作树摘要才是实际输入，不能只用最终提交号替代。第二包含 file URI、Viva proxy、idle sleep 新实现；其后补入的 **MyGo netproxy 接线已通过宿主测试和 OHOS 原生编译，尚未重新打包**。

从仓库根执行的构建命令（路径变量指向本机已安装内容）：

```sh
export DEVECO_STUDIO_HOME=/Applications/DevEco-Studio.app/Contents
export OHOS_NDK_HOME="$DEVECO_STUDIO_HOME/sdk/default/openharmony/native"
export OHOS_SDK_NATIVE="$OHOS_NDK_HOME"
export ABILITY_C_ROOT=/Volumes/PSSD/code/go/openharmony-ability-c
export ABILITY_ARKTS_ROOT=/Volumes/PSSD/code/southorange/openharmony-ability
# OHOS_GO_ROOT 指向含 BUILD-INFO.json 的 go-patch Go 1.27.3 包。
export GOTOOLCHAIN=local GOMAXPROCS=4 LC_ALL=C LANG=C
python3 scripts/build-native.py --example integration --arch arm64
python3 scripts/build-hap.py
```

新增集成探针会检查 2×1 PNG 往返、通知 response URI / 普通 URI 区分、WebView clip / 空输入区域、Cookie 属性和路径边界。它们已编译入包，**没有执行结果**；也不能代替提示框、通知、遮挡点击、代理和休眠的实际交互验收。

### DevEco 启动阻塞

用户指定只用本机 DevEco 模拟器。尝试过已有 API 26 PC / tablet 实例及本轮创建的 API 24 Phone 实例；没有改写已有实例的数据。API 24 官方镜像迁移到内置 SSD、冷启动与无窗口模式也未得到 HDC 目标。最后一次独立实例为 `parity24`：4 cores、4 GB RAM、4 GB storage、1080×2340；Emulator 26.0.0.400，HarmonyOS 6.1.1 API 24 / 6.1.0.126 SP1 镜像。

最后一次命令：

```sh
Emulator -start parity24 \
  -imageRoot /Users/ranger/Library/Caches/ability-parity-20261114/sdk \
  -instancePath /Users/ranger/.ability-emulators \
  -bootMode coldboot -hdcport 16384 -noWindow
hdc list targets
```

`hdc list targets` 为 `[Empty]`。2026-11-15 00:40:13 +08:00 的 guest kernel 日志记录 `critical service crashed foundation 4`，随后 `ExecReboot panic` 和停止全部服务；发生在应用安装之前。证据为 `emulator-api24-headless-2/`，其他尝试日志也保留在 `$EVIDENCE`。本轮创建的失败实例已停止。

因代表包尚未进入运行验收，未展开剩余示例和多架构包矩阵，也未用历史真机/旧模拟器结果替代本轮验收。仍需可启动并能连接 HDC 的本机 DevEco 实例，先验证代表包与上述边界，再进行其余示例验证。原生视频等表中源码缺口也仍然存在。

### 未使用功能的 MyGo 体积

以本轮最终上游快照与适配主线比较，相同 Go 1.27.3、CGO=0、trimpath、`mygo_noinspector`、`-s -w -X github.com/egoist/mygo.production=1`：

| 应用 | 上游 bytes | 适配 bytes | 差值 |
|---|---:|---:|---:|
| counter-native | 9,969,714 | 9,970,050 | +336 |
| hello | 9,764,770 | 9,764,914 | +144 |

证据为 `final-sizes.json` 及 linker `*-dumpdep.log`。差异来自通用 HostedBackend 分派 / 可选 renderer contract 与相关类型元数据；默认应用没有引入 OHOS SDK 或 native driver。最后补入的 opt-in netproxy hook 不增加这两个应用的大小。

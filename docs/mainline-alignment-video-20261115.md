# Viva / MyGo 主线对齐

本轮上游快照：Viva `167de96c059bd3c8b4f06f600ac10b6c7d75bf16`，MyGo
`3737de09d8a7481580f528f5dd774ca462478aa2`。各 fork 保留通用 custom backend 后合入。
最终依赖提交见 [source-pins.json](source-pins.json)。

## 新增实现

- Ability C 增加可选 AVPlayer 视频能力，默认关闭。支持文件、URL、内存数据源，播放／暂停、
  跳转、循环、倍速、音量及 CPU RGBA 帧；检查平面、步长、颜色空间及旋转，处理失败清理。
  文件／URL 要求 API 20+，内存要求 API 21；未知／HDR 格式明确失败。不是 GPU 零复制。
- Ability Go 的视频 worker 独占原生播放器；回调只通知，UI 读取不可变快照，不等待原生 IPC
  或 fence。平台及适配器关闭时释放全部播放器；C 仅保留整数回调 ID，不保留 Go 指针。
- MyGo 增加可选 `backend/media` 通用工厂，接通 `ui/video.Open/OpenURL/OpenData`；
  OHOS 实现在 Ability Go / C 中。默认桌面应用不链接该工厂。
- Viva 最新主线的 `Application.Post` 接入串行宿主队列，支持嵌套投递及关闭后丢弃。
- 集成示例增加视频界面和实际解码探针：内存／文件红蓝帧、暂停跳转、重播及关闭后无帧。
  原有基础服务、能力及主线探针独立执行，汇总错误。
- `build-hap.py --signed` 要求本地签名产物，并逐项验证其 ZIP 内容与刚构建的未签名包一致。
  签名配置、设备 profile 和凭据不提交。

## 验证状态

本轮用户已指定新连接的真机 `2LQ0223A26006180`：ALN-AL00，API 26，
OpenHarmony-7.0.0.111。其他 HDC 目标未用于本任务。
日志根目录为 `build/parity-20261115/`。以下宿主结果不能替代真机运行：

| 检查 | 当前结果 |
|---|---|
| Ability Go 根模块及两个适配器 race | 通过，含视频工厂生命期与 Viva Post |
| Viva 合入上游后的 app / gfx / ui / text / document | 通过 |
| MyGo macOS / Linux / Windows 构建及 vet，production / wasm vet | 通过 |
| MyGo text / Markdown parser / richtext、UI 增量、视频来源接口 | 通过 |
| Ability C 视频 ASAN/UBSAN | 通过：像素边界、转换、部分打开失败、数据源与帧所有权 |
| Ability C 核心 ASAN / C++ 公共头，关闭视频的 core / trimmed 构建 | 通过 |
| integration / arm64 原生库及首个 HAP | 编译／打包成功，见下表 |
| 新包真机运行 | 未执行成功：安装签名校验阻塞 |

一次补充检查误用了不存在的 `internal/markdown` 路径，并在未装字体 provider 的 custom
模式运行了 richtext 测试；原始失败日志保留。已用正确的 `ui/markdown/parser` 路径及
默认字体后端完成对应测试。另发现代理／视频辅助文件缺少构建标签，修复后适配器的
普通 vet 与 custom race / vet 均通过。

MyGo 完整测试没有记为全绿。此前完整套件的 Xcode 26 要求及其他套件超时，保留在
[历史对齐记录](mainline-alignment-20261114.md)；本轮没有延长超时掩盖问题。

## 代表包和安装证据

使用 go-patch Go 1.27.3、DevEco Studio 26.0.0 的 API 26 SDK，Ability ArkTS
`ea7ba342d3511815e0e3687d848eb18cc9d5f465`。构建阶段的 HEAD 与工作树摘要见各 manifest。

| 产物（相对日志目录） | SHA-256 | 结果 |
|---|---|---|
| `representative-1/integration-arm64.hap` | `4ab670a9a46fa96f1ec8298c2a39ee683f5817eea4f6c36811523a1626ab1830` | 真机拒绝：9568320，no signature file |
| `representative-1/integration-arm64-sdk-signed.hap` | `a9bc18d41b8d1f6c7f8e855b5dee1512d771bb50ac8c42a602fa77a160adc1f2` | 真机拒绝：9568257，fail to verify pkcs7 file |
| `representative-2/integration-arm64.hap` | `063c53c031ba111b434b74b662cd5bcf02a56a5db9493955ba621babff702dbb` | 已打包，等待 HarmonyOS 签名，未声称运行通过 |

SDK 签名使用普通应用、仅该设备的调试 profile；本地签名工具报告成功，但真机未接受。
已请求在 DevEco 为 `dev.ability.go.examples` 和该设备生成 HarmonyOS 调试签名。
没有关闭或绕过设备签名校验，也没有用旧 HAP 的运行结果代替新包。

第二包含统一错误码、关闭期间帧发布保护、文件句柄测试和签名包选择的修正。
其后补充的 MyGo 辅助文件构建标签已通过最终 arm64 原生编译（`native-integration-final.log`）；
最终 native SHA-256 为 `64204ec0583eeb43ba9129d07c829e76ee522832e4df1e919d1e9de8340c8a6d`，尚未重新打包。
机器可读结果见 [validation-20261115.json](validation-20261115.json)。
代表包尚未通过运行门槛，因此没有展开其他示例／架构的打包矩阵。

构建和安装命令：

```sh
export OHOS_GO_ROOT=/path/to/packaged/go-patch
export DEVECO_STUDIO_HOME=/Applications/DevEco-Studio.app/Contents
export ABILITY_C_ROOT=/Volumes/PSSD/code/go/openharmony-ability-c
export ABILITY_ARKTS_ROOT=/Volumes/PSSD/code/southorange/openharmony-ability
export GOMAXPROCS=4 LC_ALL=C LANG=C
python3 scripts/build-native.py --example integration --arch arm64
python3 scripts/build-hap.py
# 本地 HarmonyOS 签名配置就绪后：
python3 scripts/build-hap.py --signed --target 2LQ0223A26006180
```

## 尚未完成的边界

| 能力 | 当前边界 |
|---|---|
| MyGo 原生视频 | 源码和宿主测试完成；新包真实解码／画面／音画同步／流媒体待验证 |
| WebView 独立 DataStore | 普通 ArkWeb 存储按进程共享，未实现独立命名存储 |
| 部分浏览数据清理 | Cookies-only 和现有全清理已接线；其他集合明确 unsupported，不能声称覆盖全部 MyGo SiteData 语义 |
| 系统拖放 | 文本／文件已接线；自定义格式仅应用内，立即取消系统拖影未完成 |
| 保密剪贴板 | concealed 明确 unsupported，local-only 不等同于隐藏历史 |
| 通知 | 系统决定提醒策略；通讯通知的身份／头像语义未完成 |
| 桌面专属功能 | 文件选择器内嵌 checkbox、全局鼠标位置、任务栏进度等仍有缺口 |

## 未使用功能的体积

相同 Go 1.27.3、CGO=0、trimpath、`mygo_noinspector`、release linker flags：

| 应用 | 最新上游 bytes | 适配 bytes | 差值 |
|---|---:|---:|---:|
| counter-native | 9,969,890 | 9,970,226 | +336 |
| hello | 9,764,914 | 9,765,058 | +144 |

差值与已有 HostedBackend／可选 renderer 适配一致；新增视频工厂没有扩大默认应用。
证据为 `sizes.json` 及对应 `*-dumpdep.log`。

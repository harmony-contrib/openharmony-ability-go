# 开发与源码复现

当前以匹配的源码集合构建，不依赖尚未发布的框架扩展版本。
Viva / MyGo 保留原 module path，由本库的相对 `replace` 指向带通用后端扩展的 fork。
不要用框架上游的未修改版本替代这两个 checkout。

## 准备源码

以下命令面向新的工作目录；已有工作副本请先保留自己的改动，再核对版本。

```sh
mkdir -p project/southorange project/ohos-rs
git clone https://github.com/harmony-contrib/openharmony-ability-go.git project/southorange/openharmony-ability-go
git clone https://github.com/richerfu/viva.git project/southorange/viva
git clone https://github.com/richerfu/mygo.git project/southorange/mygo
git clone https://github.com/harmony-contrib/openharmony-ability-c.git project/ohos-rs/openharmony-ability-c
git clone https://github.com/harmony-contrib/openharmony-activity.git project/ohos-rs/openharmony-activity
cd project/southorange/openharmony-ability-go
python3 - <<'PY'
import json
import subprocess

pins = json.load(open('docs/source-pins.json'))
for key, directory in [
    ('viva', '../viva'),
    ('mygo', '../mygo'),
    ('abilityC', '../../ohos-rs/openharmony-ability-c'),
    ('arktsHost', '../../ohos-rs/openharmony-activity'),
]:
    subprocess.run(['git', '-C', directory, 'checkout', '--detach', pins[key]['revision']], check=True)
PY
```

相对目录也是 HAP 的 `ohpm-workspace.yaml` 和 `build-profile.json5` 使用的目录。
原生构建可用 `ABILITY_C_ROOT` 覆盖 C 源码位置，但修改 ArkTS 源码位置时还需同步 HAP 中的路径。

安装与 [source-pins.json](source-pins.json) 匹配的 go-patch 打包工具链，设置
`OHOS_GO_ROOT`。需包含 `BUILD-INFO.json`、`bin/go` 和 `ohos-scripts/cc-arm64`。
Go 模块按各自 `go.mod` 使用其声明的版本，适配器和示例为 Go 1.27.3。

默认 SDK 路径来自 macOS 的 DevEco Studio 26.0.0.821。
其他安装位置设置 `DEVECO_STUDIO_HOME` 为 Studio 的 `Contents` 目录，
或设置 `OHOS_NDK_HOME` 为 native SDK。HAP 编译还需匹配的 JDK、Hvigor
和 `ohpm-rs`；普通 ohpm 不能解析本工程的 `workspace:*`。

## 本地检查

在本库根目录运行；这些检查不启动模拟器：

```sh
export GOTOOLCHAIN=local
"$OHOS_GO_ROOT/bin/go" test -race ./...
"$OHOS_GO_ROOT/bin/go" vet ./...
(cd adapters/viva && "$OHOS_GO_ROOT/bin/go" test -mod=readonly -tags viva_custom_backend ./...)
(cd adapters/mygo && "$OHOS_GO_ROOT/bin/go" test -mod=readonly -race -tags mygo_host ./...)
(cd ../../ohos-rs/openharmony-ability-c && scripts/test.sh && scripts/test-plugins.sh --asan)
```

框架的自定义后端契约和检查见 Viva 的 `docs/custom-backends.md` 与 MyGo 的 `docs/host-backends.md`。
跨平台检查需区分框架原生默认构建和自定义后端构建，后者必须安装字体 provider。

HAP 构建、安装与输入验证步骤见 [README](../README.md#构建与验证)。模拟器使用
unsigned HAP，真机签名配置保留在本地。构建产物、日志、截图和凭证不提交。
Hvigor 可能重写依赖仓库中的 `BuildProfile.ets`，提交前应检查这类生成文件。

## 验证记录的版本

[source-pins.json](source-pins.json) 锁定整理后的可获取源码提交。
[validation-artifacts.json](validation-artifacts.json) 保留先前模拟器实测时的工作树摘要、
工具链和产物 SHA；其中的旧基线或空 revision 是当时尚未提交的真实状态。
整理阶段的文档、模块清理、C 格式统一和 Viva 默认非桌面构建修复不应反写历史产物记录。
重新构建后会产生新的摘要，不能要求它与历史 HAP 的 SHA 完全相同。

已有运行结果和待实现能力见 [validation.md](validation.md)。当前提交不表示全部
平台功能已完成，也不表示已完成 Vulkan 或真机运行验证。

# OpenHarmony Ability Go

通过 `openharmony-ability-c` 将原生 Go UI 应用接入 OpenHarmony / HarmonyOS `UIAbility` 与 `XComponent`（EGL / GLES 3）。
MyGo 与 Viva 仅依赖各自平台无关的外部宿主契约，OpenHarmony 平台实现留在外部适配器，业务代码保持原样。

## 目录结构

| 目录 | 职责 |
| --- | --- |
| `internal/host`、`internal/services` | 平台与框架无关的串行宿主调度、生命周期、输入、Surface 世代与类型化系统服务 |
| `internal/driver/cgo`、`internal/gpu`、`internal/typography`、`internal/driver/audio` | Ability C 桥接、EGL/GLES 租约、系统字体排版光栅化、UTF-16 IME、音频与视频 |
| `adapters/mygo`、`adapters/viva` | 各自独立的 Go module，通过 `mygo_host` / `viva_custom_backend` 对接框架 |
| `native/` | CMake 工程与 N-API 模块入口（链接 `libgoapp.a` 与 Ability C 插件） |
| `examples/mygo`、`examples/viva`、`examples/hap` | MyGo / Viva 独立 Go 示例与极简 DevEco HAP 宿主工程 |

## 应用接入

在原 `package main` 中新增一个构建受限的装配文件，业务 `main()` 与 UI 无需修改：

```go
//go:build openharmony && cgo

package main

import ohos "github.com/harmony-contrib/openharmony-ability-go/adapters/mygo"

func init() {
	ohos.Register("mygo", func() error {
		main()
		return nil
	})
}
```

- MyGo 使用 `-tags mygo_host`（通过 `host.Use` 注册，详见 [adapters/mygo/README.md](adapters/mygo/README.md)）。
- Viva 使用 `-tags viva_custom_backend`（通过 `app.UseBackend` 注册，详见 [adapters/viva/README.md](adapters/viva/README.md)）。
- 宿主模式下 `App.Run` / `RunCanvas` 注册应用后返回，由 Ability 持有生命周期直至关闭。

## 快速构建

```sh
export OHOS_GO_ROOT=/path/to/go-patch/go
# 编译 MyGo 独立示例（或改为 --example viva）
python3 scripts/build-native.py --example mygo --arch arm64
ABILITY_ARKTS_ROOT=/path/to/openharmony-ability \
  python3 scripts/build-hap.py --target 127.0.0.1:5555
python3 scripts/verify-emulator.py --target 127.0.0.1:5555 \
  --restart --resize --background --name mygo-demo
```

可选 `--example`：`mygo`、`viva`（仓库内独立示例），以及 `mygo-counter`、`mygo-gallery`、`mygo-text-input`、`mygo-music`、`viva-hello`、`viva-textfield`、`viva-input`（原仓库示例通过 Go `-overlay` 注入装配文件，不改动原业务源码）。

## 文档

- [架构与插件复用](docs/architecture.md)
- [开发与构建指南](docs/development.md)
- [依赖版本锁定](docs/source-pins.json)

项目采用 Apache-2.0 协议，第三方许可声明见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。

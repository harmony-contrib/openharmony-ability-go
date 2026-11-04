# Third-party notices

Project-owned integration code is Apache-2.0. Third-party code, media,
configuration, SDKs and linked modules keep their own applicable terms.

| Component | Source / baseline | Terms |
| --- | --- | --- |
| Viva shader / geometry semantics and Go UI dependency | `vivaui/viva`, f52d292a9f8c82077b1ebe9be2a78cf9e54d66ab | Apache-2.0; root LICENSE, licenses/Viva-NOTICE.txt and Viva-THIRD-PARTY-NOTICES.md |
| MyGo separate Go module | `egoist/mygo`, 48da1ba597de161d986707fc17fac1c4cdf4f904 | MIT, licenses/MyGo-MIT.txt |
| Ability C linked dependency | `ohos-rs/openharmony-ability-c`, 9a9d84665915ef20507be10a515464f5b89f3a7b | MIT OR Apache-2.0; MIT text retained in licenses/Ability-C-MIT.txt |
| ArkTS Ability host | `ohos-rs/openharmony-activity`, 8d15419a2dcc9f5b0f7114d3ac5a389a32a9df3d | MIT OR Apache-2.0; MIT text retained in licenses/Ability-Host-MIT.txt |
| Go image/font parsing and validation font | `golang.org/x/image` v0.46.0 | BSD-3-Clause; licenses/Go-Image-BSD.txt and Go-Fonts-BSD.txt |

`adapters/viva/internal/render/shaders/scene.*` adapts Viva's scene rules for GLES 3. The port
replaces integer/bit operations with float equivalents for the emulator and
retains explicit layer, clip, edge, rounded-rectangle and shadow semantics.
The generated C header is produced by scripts/generate-shaders.py.

The HAP skeleton/media derive from the official Native C++ templates bundled
with Huawei DevEco Studio 26.0.0.821, via Ability C's example. Original template
locations/hashes are retained in examples/hap/TEMPLATE-ORIGIN.json. Integration
changes include bundle name, NativeAbility, XComponent host, Go diagnostics,
unsigned packaging and source module wiring. Vendor template material retains
its applicable vendor terms; provenance is not a separate license grant.
No DevEco, SDK or toolchain binaries are distributed in source.

Build inputs and Go dependencies are recorded in module go.mod/go.sum and
build manifests. Check each dependency's license when redistributing a binary.

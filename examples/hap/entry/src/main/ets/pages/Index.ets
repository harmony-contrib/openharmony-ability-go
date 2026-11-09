import { DefaultXComponent, invokeNativeBackPressInterceptor } from "@ohos-rs/ability";
import { MenuBarComponent } from "@ohos-rs/ability-plugin-menu";
import native from "libentry.so";

@Entry
@Component
struct Index {
  @State result: string = "Ability Go";
  @State mounted: boolean = true;
  @State compact: boolean = false;
  private inspect(): void {
    const stats = native.readStats();
    this.result = `${stats.example}: frames=${stats.frames} events=${stats.events} wakes=${stats.wakes} generation=${stats.surfaceGeneration} origin=${stats.surfaceX},${stats.surfaceY} ${stats.detail} error=${JSON.stringify(stats.error)}`;
  }
  private choose(name: string): void {
    try {
      native.selectExample(name);
      this.result = name;
    } catch {
      this.result = `${name} is not linked in this build`;
    }
  }
  onBackPress(): boolean { return invokeNativeBackPressInterceptor("entry"); }
  private updateSurfaceOrigin(): void {
    const rect = this.getUIContext().getComponentUtils().getRectangleById("native-surface");
    native.setSurfaceOrigin(rect.screenOffset.x, rect.screenOffset.y);
  }
  build() {
    Column({ space: 8 }) {
      MenuBarComponent({ windowId: 0 })
      Row({ space: 8 }) {
        Button("Ability")
          .id("ability")
          .onClick(() => this.choose("ability"))
        Button("Viva")
          .id("viva")
          .onClick(() => this.choose("viva"))
        Button("MyGo")
          .id("mygo")
          .onClick(() => this.choose("mygo"))
        Button("Inspect")
          .id("inspect")
          .onClick(() => this.inspect())
      }.padding(8)
      Row({ space: 8 }) {
        Button(this.mounted ? "Detach surface" : "Attach surface")
          .id("toggle-surface")
          .onClick(() => {
            this.mounted = !this.mounted;
          })
        Button(this.compact ? "Expand surface" : "Compact surface")
          .id("toggle-compact")
          .onClick(() => { this.compact = !this.compact; })
        Text(this.result)
          .id("stats")
          .fontSize(12)
          .fontColor("#ffffff")
          .layoutWeight(1)
      }.padding(8)
      if (this.mounted) {
        DefaultXComponent({ moduleName: "entry" })
          .id("native-surface")
          .onAreaChange(() => this.updateSurfaceOrigin())
          .width("100%")
          .height(this.compact ? 120 : undefined)
          .layoutWeight(this.compact ? 0 : 1);
      }
      if (this.compact) { Blank().layoutWeight(1); }
    }
    .width("100%")
    .height("100%")
    .backgroundColor("#141b2b");
  }
}

import {
  DefaultXComponent,
  getNavigationPort,
  invokeNativeBackPressInterceptor,
  NavigationBottomSlotHost,
  NavigationTopSlotHost,
} from "@ohos-rs/ability";
import { MenuBarComponent } from "@ohos-rs/ability-plugin-menu";
import window from "@ohos.window";
import native from "libentry.so";

@Entry
@Component
struct Index {
  onBackPress(): boolean {
    try {
      const navPort = getNavigationPort(window.findWindow(this.getUIContext().getWindowName()));
      if (navPort?.onBackPress?.(0) === true) {
        return true;
      }
    } catch {}
    return invokeNativeBackPressInterceptor("entry");
  }

  private updateSurfaceOrigin(): void {
    const rect = this.getUIContext().getComponentUtils().getRectangleById("native-surface");
    native.setSurfaceOrigin(rect.screenOffset.x, rect.screenOffset.y);
  }

  build() {
    Column() {
      MenuBarComponent({ windowId: 0 })
      NavigationTopSlotHost({ windowId: 0 })
      DefaultXComponent({ moduleName: "entry" })
        .id("native-surface")
        .onAreaChange(() => this.updateSurfaceOrigin())
        .width("100%")
        .layoutWeight(1)
      NavigationBottomSlotHost({ windowId: 0 })
    }
    .width("100%")
    .height("100%")
  }
}

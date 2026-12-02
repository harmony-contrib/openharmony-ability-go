import { DefaultXComponent, invokeNativeBackPressInterceptor } from "@ohos-rs/ability";
import { MenuBarComponent } from "@ohos-rs/ability-plugin-menu";
import {
  handleNavigationBackPress,
  NavigationBottomTabBarComponent,
  NavigationTopBarComponent,
} from "@ohos-rs/ability-plugin-navigation";
import native from "libentry.so";

@Entry
@Component
struct Index {
  onBackPress(): boolean {
    if (handleNavigationBackPress(this.getUIContext(), 0)) {
      return true;
    }
    return invokeNativeBackPressInterceptor("entry");
  }

  private updateSurfaceOrigin(): void {
    const rect = this.getUIContext().getComponentUtils().getRectangleById("native-surface");
    native.setSurfaceOrigin(rect.screenOffset.x, rect.screenOffset.y);
  }

  build() {
    Column() {
      MenuBarComponent({ windowId: 0 })
      NavigationTopBarComponent({ windowId: 0 })
      DefaultXComponent({ moduleName: "entry" })
        .id("native-surface")
        .onAreaChange(() => this.updateSurfaceOrigin())
        .width("100%")
        .layoutWeight(1)
      NavigationBottomTabBarComponent({ windowId: 0 })
    }
    .width("100%")
    .height("100%")
  }
}

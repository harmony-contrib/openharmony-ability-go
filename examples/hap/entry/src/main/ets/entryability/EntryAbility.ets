import { PermissionPlugin } from "@ohos-rs/ability-plugin-permission";
import { ProcessPlugin } from "@ohos-rs/ability-plugin-process";
import { AccessibilityPlugin } from "@ohos-rs/ability-plugin-accessibility";
import { AutostartPlugin } from "@ohos-rs/ability-plugin-autostart";
import { DeepLinkPlugin } from "@ohos-rs/ability-plugin-deep-link";
import { GlobalShortcutPlugin } from "@ohos-rs/ability-plugin-global-shortcut";
import { MenuPlugin } from "@ohos-rs/ability-plugin-menu";
import { NavigationPlugin } from "@ohos-rs/ability-plugin-navigation";
import { StatusbarPlugin } from "@ohos-rs/ability-plugin-statusbar";
import { WebviewPlugin } from "@ohos-rs/ability-plugin-webview";
import { WindowPlugin } from "@ohos-rs/ability-plugin-window";
import { FilesPlugin } from "@ohos-rs/ability-plugin-files";
import { UrlPlugin } from "@ohos-rs/ability-plugin-url";
import { NotificationPlugin } from "@ohos-rs/ability-plugin-notification";
import { SystemStatePlugin } from "@ohos-rs/ability-plugin-system-state";
import { AppControlPlugin } from "@ohos-rs/ability-plugin-app-control";
import { NativeAbility, LazyPlugin } from "@ohos-rs/ability";
import { window } from "@kit.ArkUI";
import { BusinessError } from "@kit.BasicServicesKit";
import { hilog } from "@kit.PerformanceAnalysisKit";
import native from "libentry.so";

export default class EntryAbility extends NativeAbility {
  public bridgePlugins = [
    new LazyPlugin(() => new PermissionPlugin()),
    new LazyPlugin(() => new ProcessPlugin()),
    new LazyPlugin(() => new AccessibilityPlugin()),
    new LazyPlugin(() => new AutostartPlugin()),
    new LazyPlugin(() => new DeepLinkPlugin()),
    new LazyPlugin(() => new GlobalShortcutPlugin()),
    new LazyPlugin(() => new MenuPlugin()),
    new LazyPlugin(() => new NavigationPlugin()),
    new LazyPlugin(() => new StatusbarPlugin()),
    new LazyPlugin(() => new WebviewPlugin()),

    new LazyPlugin(() => new WindowPlugin()),
    new LazyPlugin(() => new FilesPlugin()),
    new LazyPlugin(() => new UrlPlugin()),
    new LazyPlugin(() => new NotificationPlugin({ scheme: "abilitygo" })),
    new LazyPlugin(() => new SystemStatePlugin()),
    new LazyPlugin(() => new AppControlPlugin()),
  ];
  public moduleName: string = "entry";
  public defaultPage: boolean = false;
  protected override async loadWindowStageContent(stage: window.WindowStage): Promise<void> {
    native.setExitHandler(() => {
      this.context.terminateSelf().catch((error: BusinessError) => {
        hilog.error(0, "AbilityGoHost", "terminateSelf failed: %{public}s", error.message);
      });
    });
    await stage.loadContent("pages/Index");
  }
}

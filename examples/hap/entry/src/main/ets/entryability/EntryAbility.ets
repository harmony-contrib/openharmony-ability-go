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

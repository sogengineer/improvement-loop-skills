import { Button } from "@astryxdesign/core/Button";
import { Heading } from "@astryxdesign/core/Heading";
import { Icon } from "@astryxdesign/core/Icon";
import type { ReactNode, Ref } from "react";
import type { AlertPermission } from "@/domain/alert-permission";
import type { HeadView } from "@/domain/views/head.view";
import { useCopy } from "@/interface/app/CopyContext";
import { ADD_ICON } from "@/interface/copy/ui-icons";
import { AlertSwitch } from "@/interface/parts/AlertSwitch";
import { RunnerPill } from "@/interface/parts/RunnerPill";
import { StaleNote } from "@/interface/parts/StaleNote";
import { ViewSwitch } from "@/interface/parts/ViewSwitch";

/** 頭の行。小見出しと題・通知・ランナーの合図・設定・画面の切り替え。更新が止まったら合図の代わりに知らせを出す */
export function PageHead({
  view,
  stale,
  alerts,
  onAsk,
  titleRef,
  modes,
  steer,
}: {
  readonly view: HeadView;
  readonly stale: string | null;
  readonly alerts: AlertPermission;
  readonly onAsk: () => void;
  readonly titleRef: Ref<HTMLHeadingElement>;
  readonly modes: ReactNode;
  readonly steer: "primary" | "plain" | "none";
}): ReactNode {
  const { crumbText, headTitleText, roundLineText, STEER } = useCopy();
  const line = roundLineText(view.round, view.line);
  return (
    <header className="lb-head">
      <div className="lb-head-title">
        <p className="lb-sup">{crumbText(view.crumb)}</p>
        <Heading level={3} accessibilityLevel={1} ref={titleRef} tabIndex={-1}>
          {headTitleText(view.title)}
        </Heading>
        {line !== null && <p className="lb-sup lb-head-line">{line}</p>}
      </div>
      <div className="lb-head-end">
        <AlertSwitch permission={alerts} onAsk={onAsk} />
        <div className="lb-status" role="status">
          {stale !== null && <StaleNote clock={stale} />}
        </div>
        {stale === null && view.pill !== null && <RunnerPill view={view.pill} />}
        {modes}
        <ViewSwitch views={view.views} />
        {view.steer !== null && steer !== "none" && (
          <Button
            {...(steer === "primary" ? {} : { className: "lb-outline" })}
            variant={steer === "primary" ? "primary" : "secondary"}
            size="lg"
            label={STEER.open}
            icon={<Icon icon={ADD_ICON} size="sm" />}
            href={view.steer}
          />
        )}
      </div>
    </header>
  );
}

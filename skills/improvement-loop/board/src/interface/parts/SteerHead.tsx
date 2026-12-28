import { Button } from "@astryxdesign/core/Button";
import { Heading } from "@astryxdesign/core/Heading";
import { Icon } from "@astryxdesign/core/Icon";
import type { ReactNode, Ref } from "react";
import { PREV_ICON } from "@/interface/copy/ui-icons";
import { STEER } from "@/interface/copy/ui-labels";
import { StaleNote } from "@/interface/parts/StaleNote";

/** 追加の指定の画面の頭の行。戻る先は開く前にいた所なので、画面の切り替えは出さない */
export function SteerHead({
  back,
  stale,
  titleRef,
}: {
  readonly back: string;
  readonly stale: string | null;
  readonly titleRef: Ref<HTMLHeadingElement>;
}): ReactNode {
  return (
    <header className="lb-head lb-steer-head">
      <Button size="lg" label={STEER.back} icon={<Icon icon={PREV_ICON} size="sm" />} href={back} />
      <div className="lb-head-title">
        <Heading level={3} accessibilityLevel={1} ref={titleRef} tabIndex={-1}>
          {STEER.open}
        </Heading>
      </div>
      <div className="lb-status" role="status">
        {stale !== null && <StaleNote clock={stale} />}
      </div>
    </header>
  );
}

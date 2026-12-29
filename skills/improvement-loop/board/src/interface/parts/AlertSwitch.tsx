import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import type { ReactNode } from "react";
import type { AlertPermission } from "@/domain/alert-permission";
import { useCopy } from "@/interface/app/CopyContext";
import { ALERT_ICON } from "@/interface/copy/ui-icons";
import { StatusMark } from "@/interface/parts/StatusMark";

/** 通知を許すためのボタン。許した後は「通知オン」だけを出す */
export function AlertSwitch({
  permission,
  onAsk,
}: {
  readonly permission: AlertPermission;
  readonly onAsk: () => void;
}): ReactNode {
  const { UI } = useCopy();
  if (permission === "denied" || permission === "unsupported") {
    return null;
  }
  return permission === "default" ? (
    <Button
      className="lb-alert"
      variant="ghost"
      size="lg"
      label={UI.alertAsk}
      icon={<Icon icon={ALERT_ICON} size="sm" />}
      onClick={onAsk}
    />
  ) : (
    <StatusMark tone="mute" icon={ALERT_ICON}>
      {UI.alertOn}
    </StatusMark>
  );
}

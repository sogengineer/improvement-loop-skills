import { HStack } from "@astryxdesign/core/HStack";
import { Icon } from "@astryxdesign/core/Icon";
import { Text } from "@astryxdesign/core/Text";
import type { LucideIcon } from "lucide-react";
import type { ReactNode } from "react";
import type { Tone } from "@/domain/marks";

/** 状態は色だけで伝えないため、アイコンと言葉を必ず組で出す。色を持つのはアイコンだけ（AC3）。字の大きさは置いた所に従う */
export function StatusMark({
  tone,
  icon,
  children,
}: {
  readonly tone: Tone;
  readonly icon: LucideIcon;
  readonly children: ReactNode;
}): ReactNode {
  return (
    <HStack as="span" gap={1} align="start">
      <span className="lb-mark-icon" data-tone={tone}>
        <Icon icon={icon} size="sm" />
      </span>
      <Text type="inherit" color="inherit">
        {children}
      </Text>
    </HStack>
  );
}

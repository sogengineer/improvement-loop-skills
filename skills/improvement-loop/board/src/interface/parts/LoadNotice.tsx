import { Banner } from "@astryxdesign/core/Banner";
import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import { Skeleton } from "@astryxdesign/core/Skeleton";
import { Text } from "@astryxdesign/core/Text";
import { VStack } from "@astryxdesign/core/VStack";
import type { ReactNode } from "react";
import type { LoadKind } from "@/domain/poll-plan";
import { useCopy } from "@/interface/app/CopyContext";
import { UNREADABLE_ICON } from "@/interface/copy/ui-icons";

const BLOCK_HEIGHT = "calc(var(--spacing-12) * 3)";

/** 読み終わるまで、灰の四角を出す */
export function Loading(): ReactNode {
  const { UI } = useCopy();
  return (
    <VStack gap={3} role="status">
      <Text>{UI.loading}</Text>
      <Skeleton height={BLOCK_HEIGHT} />
    </VStack>
  );
}

/** データを描けないときの知らせ。最初の取得の前は灰の枠、読めないときは理由と読み込み直すボタン */
export function LoadNotice({ kind, onReload }: { readonly kind: LoadKind; readonly onReload: () => void }): ReactNode {
  const { loadMessage, UI } = useCopy();
  if (kind === "loading" || kind === "ok") {
    return <Loading />;
  }
  return (
    <VStack gap={3} align="start">
      <Banner
        status="error"
        icon={<Icon icon={UNREADABLE_ICON} />}
        title={UI.unreadableTitle}
        description={loadMessage(kind)}
        collapsible={false}
      />
      <Button variant="primary" size="lg" label={UI.reload} onClick={onReload} />
    </VStack>
  );
}

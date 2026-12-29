import { Link } from "@astryxdesign/core/Link";
import type { ReactNode } from "react";
import { useCopy } from "@/interface/app/CopyContext";

/** PR の番号。URL があれば新しいタブのリンクにする（外へ出るアイコンは Link が付ける） */
export function PrLink({
  number,
  url,
  full = false,
}: {
  readonly number: number | null;
  readonly url: string | null;
  readonly full?: boolean;
}): ReactNode {
  const { fullPrName, prName, UI } = useCopy();
  const words = full ? fullPrName(number) : prName(number);
  return (
    <span className="lb-pr">
      {url === null ? (
        words
      ) : (
        <Link
          href={url}
          label={UI.openPr}
          newTabLabel={UI.newTab}
          isExternalLink
          type="inherit"
          color="inherit"
          hasUnderline
        >
          {words}
        </Link>
      )}
    </span>
  );
}

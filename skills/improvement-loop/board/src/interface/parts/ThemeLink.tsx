import { Link } from "@astryxdesign/core/Link";
import type { ReactNode } from "react";
import type { FreeText } from "@/contract/free-text";
import { Prose } from "@/interface/parts/Prose";

/** テーマの題。行（カードや一覧の1行）の全体を押せるようにするリンク */
export function ThemeLink({ href, title }: { readonly href: string; readonly title: FreeText }): ReactNode {
  return (
    <div className="lb-title">
      <Link href={href} className="lb-hit" type="inherit" color="inherit">
        <Prose text={title} />
      </Link>
    </div>
  );
}

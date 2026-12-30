import { Link } from "@astryxdesign/core/Link";
import type { ReactNode } from "react";
import type { ViewLink } from "@/domain/views/head.view";
import { useCopy } from "@/interface/app/CopyContext";

/** 画面の切り替え。値の選択でなく画面の移りなので、SegmentedControl でなくリンクにする */
export function ViewSwitch({ views }: { readonly views: readonly ViewLink[] }): ReactNode {
  const { UI, VIEW_NAMES } = useCopy();
  return (
    <nav className="lb-views" aria-label={UI.views}>
      {views.map(({ id, href, count, selected }) => (
        <Link
          key={id}
          className="lb-view-link"
          href={href}
          type="inherit"
          color="inherit"
          aria-current={selected ? "page" : undefined}
        >
          {VIEW_NAMES[id]} <span className="lb-view-count">{count}</span>
        </Link>
      ))}
    </nav>
  );
}

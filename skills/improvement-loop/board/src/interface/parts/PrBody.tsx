import { Collapsible } from "@astryxdesign/core/Collapsible";
import { Link } from "@astryxdesign/core/Link";
import type { ReactNode } from "react";
import type { BodyPart } from "@/contract/loop-board.types";
import { useCopy } from "@/interface/app/CopyContext";
import { MarkdownProse, Prose } from "@/interface/parts/Prose";

type Frame = { readonly url: string | null; readonly top: 4 | 5 };

function Figure({ url }: { readonly url: string | null }): ReactNode {
  const { UI } = useCopy();
  return (
    <p className="lb-body-figure">
      {url === null ? (
        UI.figure
      ) : (
        <Link href={url} newTabLabel={UI.newTab} isExternalLink type="inherit" color="inherit" hasUnderline>
          {UI.figure}
        </Link>
      )}
    </p>
  );
}

function Part({ part, ...frame }: Frame & { readonly part: BodyPart }): ReactNode {
  const { UI } = useCopy();
  switch (part.kind) {
    case "text":
      return <MarkdownProse text={part.text} top={frame.top} />;
    case "figure":
      return <Figure url={frame.url} />;
    case "fold":
      return (
        <div className="lb-body-fold">
          <Collapsible
            defaultIsOpen={false}
            trigger={
              <span className="lb-list-rest">
                <Prose text={part.title} blank={UI.foldBlank} />
              </span>
            }
          >
            <PrBody parts={part.parts} {...frame} />
          </Collapsible>
        </div>
      );
  }
}

/** PR の本文。部分は比べられず入れ替わりもしないので、並びの番号から key を作る */
export function PrBody({ parts, ...frame }: Frame & { readonly parts: readonly BodyPart[] }): ReactNode {
  return (
    <div className="lb-body-parts">
      {parts
        .map((part, i) => ({ id: `part-${String(i)}`, part }))
        .map(({ id, part }) => (
          <Part key={id} part={part} {...frame} />
        ))}
    </div>
  );
}

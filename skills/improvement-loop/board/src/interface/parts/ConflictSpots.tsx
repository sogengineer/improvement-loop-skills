import type { ReactNode } from "react";
import type { FreeText } from "@/contract/free-text";
import type { SolveView, Spot } from "@/domain/views/solve.view";
import { useCopy } from "@/interface/app/CopyContext";
import { Prose } from "@/interface/parts/Prose";

/** 片側の題。分からない側は「—」にし、左右の高さと意味を崩さない */
function Side({ label, titles }: { readonly label: string; readonly titles: readonly FreeText[] }): ReactNode {
  const { SOLVE } = useCopy();
  return (
    <div className="lb-spot-side">
      <span className="lb-spot-label">{label}</span>
      {titles.length === 0 ? (
        <span>{SOLVE.noTitle}</span>
      ) : (
        titles
          .map((title, i) => ({ title, id: `${label}${String(i)}` }))
          .map(({ title, id }) => <Prose key={id} text={title} />)
      )}
    </div>
  );
}

function Card({ spot, base }: { readonly spot: Spot; readonly base: string }): ReactNode {
  const { SOLVE, theirSideText } = useCopy();
  return (
    <li className="lb-spot">
      <h3>{spot.name}</h3>
      <div className="lb-spot-sides">
        <Side label={SOLVE.mine} titles={spot.mine} />
        <Side label={theirSideText(base)} titles={spot.theirs} />
      </div>
    </li>
  );
}

/** ぶつかった所のカード。調べている間と調べられないときは1文だけにする */
export function ConflictSpots({ spots, base }: Pick<SolveView, "spots" | "base">): ReactNode {
  const { repoPrText, restDocumentsText, restFilesText, SOLVE } = useCopy();
  if (spots.load !== "ok") {
    return <p role="status">{spots.load === "reading" ? SOLVE.reading : SOLVE.unread}</p>;
  }
  const rest = [
    ...(spots.more > 0 ? [restFilesText(spots.more)] : []),
    ...(spots.documents > 0 ? [restDocumentsText(spots.documents)] : []),
  ];
  return (
    <>
      {spots.groups.map((group) => (
        <section className="lb-spot-group" key={group.number}>
          {group.repo !== null && <p className="lb-pull-repo">{repoPrText(group)}</p>}
          <ul>
            {group.files.map((spot) => (
              <Card key={spot.key} spot={spot} base={base} />
            ))}
          </ul>
        </section>
      ))}
      {rest.map((text) => (
        <p className="lb-sup" key={text}>
          {text}
        </p>
      ))}
    </>
  );
}

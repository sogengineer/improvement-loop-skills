import type { ReactNode } from "react";
import type { PullFacts, PullView } from "@/domain/views/pull.view";
import { useCopy } from "@/interface/app/CopyContext";
import { Prose } from "@/interface/parts/Prose";

function Fact({ name, children }: { readonly name: string; readonly children: ReactNode }): ReactNode {
  return (
    <div>
      <dt>{name}</dt>
      <dd>{children}</dd>
    </div>
  );
}

function Checks({ checks }: { readonly checks: PullFacts["checks"] }): ReactNode {
  const { FOOT_JOIN, pullChecksText } = useCopy();
  const names = checks.kind === "failed" ? checks.names : [];
  return (
    <>
      {pullChecksText(checks)}
      {names
        .map((name, i) => ({ id: `check-${String(i)}`, name, join: i === 0 ? "" : FOOT_JOIN }))
        .map(({ id, name, join }) => (
          <span key={id}>
            {join}
            <Prose text={name} display="inline" />
          </span>
        ))}
    </>
  );
}

function PullRows({ facts }: { readonly facts: PullFacts }): ReactNode {
  const { FACT_NAMES, momentText, pullChangesText } = useCopy();
  return (
    <>
      <Fact name={FACT_NAMES.checks}>
        <Checks checks={facts.checks} />
      </Fact>
      <Fact name={FACT_NAMES.changes}>{pullChangesText(facts)}</Fact>
      <Fact name={FACT_NAMES.opened}>{momentText(facts.opened)}</Fact>
    </>
  );
}

function EndedRows({
  ended,
  merged,
}: {
  readonly ended: NonNullable<PullView["ended"]>;
  readonly merged: boolean;
}): ReactNode {
  const { FACT_NAMES, momentText } = useCopy();
  return (
    <>
      {ended.at !== null && (
        <Fact name={merged ? FACT_NAMES.merged : FACT_NAMES.abandoned}>{momentText(ended.at)}</Fact>
      )}
      {ended.why !== null && (
        <Fact name={FACT_NAMES.why}>
          <Prose text={ended.why} />
        </Fact>
      )}
    </>
  );
}

/** 事実の表。まだ読めていない値の行は出さない */
export function PullFactList({ view }: { readonly view: PullView }): ReactNode {
  const { approveFactText, FACT_NAMES, UI } = useCopy();
  const facts = view.pulls.kind === "ok" ? view.pulls.facts : null;
  return (
    <dl className="lb-pull-facts">
      <Fact name={FACT_NAMES.request}>{view.human ? UI.byHuman : UI.byAi}</Fact>
      {view.approve !== null && <Fact name={FACT_NAMES.approve}>{approveFactText(view.approve)}</Fact>}
      {facts !== null && <PullRows facts={facts} />}
      {view.ended !== null && <EndedRows ended={view.ended} merged={view.state === "merged"} />}
    </dl>
  );
}

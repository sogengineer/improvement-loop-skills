import type { ReactNode } from "react";
import type { Figures, FiguresView, ModelTokens } from "@/domain/views/figures.view";
import { useCopy } from "@/interface/app/CopyContext";

function Fact({ name, children }: { readonly name: string; readonly children: ReactNode }): ReactNode {
  return (
    <div>
      <dt className="lb-sup">{name}</dt>
      <dd>{children}</dd>
    </div>
  );
}

function Short({ figures }: { readonly figures: Figures }): ReactNode {
  const { durationText, tokensLine, UI, untouchedText } = useCopy();
  return (
    <dl className="lb-figures">
      <Fact name={UI.untouched}>{untouchedText(figures.percent, figures.untouched, figures.adopted)}</Fact>
      {figures.median !== null && <Fact name={UI.median}>{durationText(figures.median)}</Fact>}
      {figures.tokens.length > 0 && <Fact name={UI.tokens}>{tokensLine(figures.tokens)}</Fact>}
    </dl>
  );
}

function Pips({ untouched, adopted }: { readonly untouched: number; readonly adopted: number }): ReactNode {
  const { pipsLabel } = useCopy();
  const pips = Array.from({ length: adopted }, (_, n) => ({ id: `pip-${String(n)}`, done: n < untouched }));
  return (
    <div className="lb-pips" role="img" aria-label={pipsLabel(untouched, adopted)}>
      {pips.map((pip) => (
        <i key={pip.id} data-done={pip.done} />
      ))}
    </div>
  );
}

function TokenBars({ tokens }: { readonly tokens: readonly ModelTokens[] }): ReactNode {
  const { tokenText } = useCopy();
  return (
    <div className="lb-tokens">
      {tokens.map((t) => (
        <div className="lb-token" key={t.model}>
          <span>{t.model}</span>
          <svg className="lb-token-bar" aria-hidden="true">
            <rect width={`${String(t.share)}%`} height="100%" fill="currentColor" />
          </svg>
          <span>{tokenText(t)}</span>
        </div>
      ))}
    </div>
  );
}

function Group({ name, children }: { readonly name: string; readonly children: ReactNode }): ReactNode {
  return (
    <section>
      <h2>{name}</h2>
      <dl>{children}</dl>
    </section>
  );
}

function Groups({ figures }: { readonly figures: Figures }): ReactNode {
  const { countText, durationText, FIGURE_GROUPS, percentText, timesText, UI } = useCopy();
  return (
    <div className="lb-groups">
      <Group name={FIGURE_GROUPS.result}>
        <div>
          <dt className="lb-sup">{UI.untouched}</dt>
          <dd>{percentText(figures.percent)}</dd>
          <dd>
            <Pips untouched={figures.untouched} adopted={figures.adopted} />
          </dd>
        </div>
        {figures.median !== null && <Fact name={UI.median}>{durationText(figures.median)}</Fact>}
      </Group>
      <Group name={FIGURE_GROUPS.effort}>
        <Fact name={UI.asks}>{countText(figures.asks)}</Fact>
        <Fact name={UI.answerTime}>{durationText(figures.answer)}</Fact>
      </Group>
      <Group name={FIGURE_GROUPS.breakdown}>
        {figures.tokens.length > 0 && (
          <div className="lb-fig-wide">
            <dt className="lb-sup">{UI.tokens}</dt>
            <dd>
              <TokenBars tokens={figures.tokens} />
            </dd>
          </div>
        )}
        <Fact name={UI.restarts}>{timesText(figures.restarts)}</Fact>
        <Fact name={UI.reschedules}>{timesText(figures.reschedules)}</Fact>
      </Group>
    </div>
  );
}

/** 対応待ちが無いことが周の終わりの条件なので、対応待ちはいつも0件 */
function Final({ merged, figures }: { readonly merged: number; readonly figures: Figures | null }): ReactNode {
  const { countText, DONE_GROUPS, UI } = useCopy();
  return (
    <div className="lb-final">
      <dl className="lb-final-top">
        <Fact name={DONE_GROUPS.merged}>{countText(merged)}</Fact>
        <Fact name={UI.turns}>{countText(0)}</Fact>
      </dl>
      {figures === null ? <p className="lb-sup">{UI.fewFigures}</p> : <Groups figures={figures} />}
    </div>
  );
}

/** 周の数字。カンバンの下の3つと、周の終わりの大きい形 */
export function RoundFigures({ view }: { readonly view: FiguresView }): ReactNode {
  const { UI } = useCopy();
  switch (view.kind) {
    case "few":
      return <div className="lb-sup">{UI.fewFigures}</div>;
    case "some":
      return <Short figures={view.figures} />;
    case "final":
      return <Final merged={view.merged} figures={view.figures} />;
  }
}

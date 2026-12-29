import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import { type ReactNode, useId } from "react";
import type { QueuedRequest } from "@/domain/steering";
import type { Card, IntakeCard, MergeCard, QueuedCard, WorkCard } from "@/domain/views/kanban.view";
import { useCopy } from "@/interface/app/CopyContext";
import { GO_ICON } from "@/interface/copy/ui-icons";
import { PrLink } from "@/interface/parts/PrLink";
import { Prose } from "@/interface/parts/Prose";
import { PullChip, StateChip } from "@/interface/parts/StateChip";
import { ThemeLink } from "@/interface/parts/ThemeLink";

const SUMMARY_LINES = 3;

/** 新設: 次の周へ回す要求の取り消しを始める操作。送れない画面では null（流用しない） */
export type OnCancel = ((queued: QueuedRequest) => void) | null;

/** 項目の途中で折れないよう、1つずつ包む。リポジトリとループは同じ名になりうるので、字を key にしない */
function PartsLine({ className, parts }: { readonly className: string; readonly parts: readonly string[] }): ReactNode {
  const { FOOT_JOIN } = useCopy();
  const items = parts.map((part, n) => ({
    id: `part-${String(n)}`,
    part,
    join: n === parts.length - 1 ? "" : FOOT_JOIN,
  }));
  return items.length === 0 ? null : (
    <p className={className}>
      {items.map(({ id, part, join }) => (
        <span className="lb-part" key={id}>
          {`${part}${join}`}
        </span>
      ))}
    </p>
  );
}

function PlaceLine({ parts }: { readonly parts: readonly string[] }): ReactNode {
  return <PartsLine className="lb-sup lb-place" parts={parts} />;
}

function WorkBody({ card }: { readonly card: WorkCard }): ReactNode {
  const { cardStateText, footText, requestPlaceParts } = useCopy();
  return (
    <li className="lb-card" data-mine={card.mine}>
      <div className="lb-chips">
        <StateChip tone={card.mark.tone}>{cardStateText(card)}</StateChip>
      </div>
      <ThemeLink href={card.href} title={card.title} />
      {card.summary !== null && (
        <div className="lb-sup">
          <Prose text={card.summary} maxLines={SUMMARY_LINES} />
        </div>
      )}
      <PlaceLine parts={requestPlaceParts(card.human, card.place)} />
      <PartsLine className="lb-card-foot" parts={card.foot.map(footText)} />
    </li>
  );
}

function MergeBody({ card }: { readonly card: MergeCard }): ReactNode {
  const { afterText, requestPlaceParts, UI } = useCopy();
  return (
    <li className="lb-card">
      <div className="lb-chips">
        <PullChip state={card.state} />
      </div>
      <ThemeLink href={card.href} title={card.title} />
      <PlaceLine parts={requestPlaceParts(card.human, card.place)} />
      <div className="lb-card-foot lb-card-pr">
        {card.prs.map((pr) => (
          <PrLink key={`${String(pr.repo)}#${String(pr.number)}`} number={pr.number} url={pr.url} full />
        ))}
      </div>
      {card.after.length > 0 && <p className="lb-sup">{afterText(card.after)}</p>}
      <p className="lb-sup lb-card-go">
        {UI.openDone}
        <Icon icon={GO_ICON} size="xsm" />
      </p>
    </li>
  );
}

function IntakeBody({ card }: { readonly card: IntakeCard }): ReactNode {
  const { placeParts, UI } = useCopy();
  return (
    <li className="lb-card">
      <div className="lb-chips">
        <StateChip tone="now">{UI.intake}</StateChip>
      </div>
      <p>{UI.intakeNote}</p>
      <PlaceLine parts={placeParts(card.place)} />
    </li>
  );
}

/** 同じ名のボタンが並ぶので、どの要求の物かを題で説明する */
function QueuedBody({ card, onCancel }: { readonly card: QueuedCard; readonly onCancel: OnCancel }): ReactNode {
  const { placeParts, queuedAtText, STEER } = useCopy();
  const id = useId();
  return (
    <li className="lb-card">
      <div className="lb-chips">
        <StateChip tone="mute">{STEER.queuedChip}</StateChip>
      </div>
      <div className="lb-title" id={id}>
        <Prose text={card.queued.title} />
      </div>
      <p className="lb-sup">{queuedAtText(card)}</p>
      <PlaceLine parts={placeParts(card.place)} />
      {card.unread && <p>{STEER.unread}</p>}
      {onCancel !== null && (
        <div>
          <Button
            className="lb-outline"
            size="lg"
            label={STEER.cancel}
            aria-describedby={id}
            onClick={() => {
              onCancel(card.queued);
            }}
          />
        </div>
      )}
    </li>
  );
}

/** カンバンのカード1枚。どこを押しても題のリンクになる（PR のリンクだけは上に出す）。受け付け中と次の周へ回す要求は開けない */
export function ThemeCard({ card, onCancel }: { readonly card: Card; readonly onCancel: OnCancel }): ReactNode {
  switch (card.kind) {
    case "work":
      return <WorkBody card={card} />;
    case "merge":
      return <MergeBody card={card} />;
    case "intake":
      return <IntakeBody card={card} />;
    case "queued":
      return <QueuedBody card={card} onCancel={onCancel} />;
  }
}

import { Badge } from "@astryxdesign/core/Badge";
import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import { Link } from "@astryxdesign/core/Link";
import type { LucideIcon } from "lucide-react";
import { type ReactNode, type Ref, useRef } from "react";
import type { DrawerView } from "@/domain/views/drawer.view";
import type { DidView, GroupView, HandoffView, Source } from "@/domain/views/handoff.view";
import { useCopy } from "@/interface/app/CopyContext";
import { FLOW_ICON, NEXT_ICON, PREV_ICON } from "@/interface/copy/ui-icons";
import { PrLink } from "@/interface/parts/PrLink";
import { TextList } from "@/interface/parts/TextList";

const END_CHIPS = { pass: "green", back: "yellow", ask: "yellow", abandon: "neutral" } as const;

type Merge = DrawerView["merge"];

/** 受け渡しの相手。これから通る駅と、駅でない相手は字だけ */
function Partner({ source, words }: { readonly source: Source; readonly words: string }): ReactNode {
  const href = source.kind === "step" ? source.stop.href : null;
  return href === null ? (
    <span>{words}</span>
  ) : (
    <Link className="lb-stop-link" href={href} type="inherit" color="inherit" hasUnderline>
      {words}
    </Link>
  );
}

function CountLine({ children }: { readonly children: string }): ReactNode {
  return (
    <ul className="lb-list">
      <li>{children}</li>
    </ul>
  );
}

function GroupItems({ group, merge }: { readonly group: GroupView; readonly merge: Merge }): ReactNode {
  const { changesText, checksText, UI } = useCopy();
  switch (group.kind) {
    case "changes":
      return <CountLine>{changesText(group.count)}</CountLine>;
    case "checks":
      return <CountLine>{checksText(group.count)}</CountLine>;
    case "pull":
      return merge === null ? (
        <p>{UI.pullMade}</p>
      ) : (
        <span className="lb-pr-start">
          <PrLink number={merge.number} url={merge.url} full />
        </span>
      );
    default:
      return group.items.length + group.more === 0 ? null : <TextList items={group.items} more={group.more} />;
  }
}

type NameOf = (kind: GroupView["kind"]) => string;

function Group({
  group,
  merge,
  nameOf,
}: {
  readonly group: GroupView;
  readonly merge: Merge;
  readonly nameOf: NameOf;
}): ReactNode {
  const { fromText } = useCopy();
  const { kind, from } = group;
  const words = from === null ? null : fromText(from);
  return (
    <div className="lb-group">
      <div className="lb-group-head">
        <h4>{nameOf(kind)}</h4>
        {from !== null && words !== null && <Partner source={from} words={words} />}
      </div>
      <GroupItems group={group} merge={merge} />
    </div>
  );
}

/** 組は同じ種類が2つ来うるので、並びの番号から key を作る。駅が替われば開いた箇条を持ち越さない */
function Groups({
  at,
  groups,
  merge,
  nameOf,
}: {
  readonly at: number;
  readonly groups: readonly GroupView[];
  readonly merge: Merge;
  readonly nameOf: NameOf;
}): ReactNode {
  return groups
    .map((group, i) => ({ id: `group-${String(at)}-${String(i)}`, group }))
    .map(({ id, group }) => <Group key={id} group={group} merge={merge} nameOf={nameOf} />);
}

function Arrow(): ReactNode {
  return (
    <span className="lb-handoff-arrow">
      <Icon icon={FLOW_ICON} size="sm" />
    </span>
  );
}

function Did({ did }: { readonly did: DidView }): ReactNode {
  const { againTexts, didText, UI } = useCopy();
  const listed = did.phase === "done" && did.end !== "ask" && did.end !== "abandon" && did.commits.length > 0;
  return (
    <section className="lb-did">
      <h3>{UI.did}</h3>
      {listed ? <TextList items={did.commits} /> : <p>{didText(did)}</p>}
      {againTexts(did.again).map((text) => (
        <p key={text}>{text}</p>
      ))}
    </section>
  );
}

function SentBox({ view, merge }: { readonly view: HandoffView; readonly merge: Merge }): ReactNode {
  const { END_NAMES, groupName, toText, UI } = useCopy();
  const { to, end, sent, did } = view;
  return (
    <section className="lb-io">
      <div className="lb-group-head">
        <h3>{UI.sent}</h3>
        {to !== null && <Partner source={to} words={toText(to)} />}
        {end !== null && (
          <span className="lb-io-end">
            <Badge className="lb-chip" variant={END_CHIPS[end]} label={END_NAMES[end]} />
          </span>
        )}
      </div>
      {sent.length === 0 && <p>{did.phase === "done" ? UI.sentNone : UI.sentLater}</p>}
      <Groups at={view.at} groups={sent} merge={merge} nameOf={groupName} />
    </section>
  );
}

function StepButton({
  href,
  label,
  icon,
}: {
  readonly href: string | null;
  readonly label: string;
  readonly icon: LucideIcon;
}): ReactNode {
  return (
    <Button
      className="lb-outline"
      size="lg"
      isIconOnly
      label={label}
      icon={<Icon icon={icon} size="sm" />}
      isDisabled={href === null}
      {...(href === null ? {} : { href })}
    />
  );
}

/** 右の列が自分で送れる（箱を持つ）ときは先頭へ戻す。1列のときは、問いか受け渡しが見える所まで送る */
function showStop(panel: HTMLElement, asking: boolean): void {
  const side = panel.parentElement;
  if (side !== null && side.getClientRects().length > 0) {
    side.scrollTop = 0;
    return;
  }
  const target = asking ? side?.firstElementChild : panel;
  target?.scrollIntoView({ block: "nearest" });
}

/** 選んだ駅の受け渡し。place は URL の位置で、読み直しで今の駅が進んだだけのときは画面を動かさない */
export function HandoffPanel({
  view,
  merge,
  place,
  asking,
  headRef,
}: {
  readonly view: HandoffView;
  readonly merge: Merge;
  readonly place: string;
  readonly asking: boolean;
  readonly headRef: Ref<HTMLHeadingElement>;
}): ReactNode {
  const { receivedName, stopText, UI, whoText } = useCopy();
  const shown = useRef(place);
  const follow = (panel: HTMLElement | null): void => {
    if (panel !== null && shown.current !== place) {
      shown.current = place;
      showStop(panel, asking);
    }
  };
  return (
    <div className="lb-handoff" ref={follow}>
      <div className="lb-handoff-head">
        <div>
          <div aria-live="polite">
            <h2 key={view.at} ref={headRef} tabIndex={-1}>
              {stopText(view.stop)}
            </h2>
          </div>
          <p className="lb-sup">{whoText(view)}</p>
        </div>
        <StepButton href={view.prev} label={UI.prevStop} icon={PREV_ICON} />
        <StepButton href={view.next} label={UI.nextStop} icon={NEXT_ICON} />
      </div>
      <section className="lb-io">
        <h3>{UI.received}</h3>
        {view.received.length === 0 && <p>{UI.receivedNone}</p>}
        <Groups at={view.at} groups={view.received} merge={merge} nameOf={receivedName} />
      </section>
      <Arrow />
      <Did did={view.did} />
      <Arrow />
      <SentBox view={view} merge={merge} />
    </div>
  );
}

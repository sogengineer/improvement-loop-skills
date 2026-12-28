import { Collapsible } from "@astryxdesign/core/Collapsible";
import type { ReactNode } from "react";
import type { SteerNow as Now, SteerTarget, SteerView } from "@/domain/views/steer.view";
import { markIcon, SENT_ICONS } from "@/interface/copy/ui-icons";
import { countText, drawerCrumb, STEER, targetStateText } from "@/interface/copy/ui-labels";
import { Criteria } from "@/interface/parts/Criteria";
import { DetailNotice } from "@/interface/parts/DetailNotice";
import { Prose } from "@/interface/parts/Prose";
import { StatusMark } from "@/interface/parts/StatusMark";

type ThemeNow = Extract<Now, { kind: "theme" }>;

function AddedItem({ text, done }: Omit<ThemeNow["added"][number], "id">): ReactNode {
  return (
    <li>
      <Prose text={text} />
      <div className="lb-sup">
        <StatusMark tone={done ? "done" : "mute"} icon={SENT_ICONS[done ? "closed" : "waiting"]}>
          {done ? STEER.taken : STEER.notTaken}
        </StatusMark>
      </div>
    </li>
  );
}

function Added({ added }: Pick<ThemeNow, "added">): ReactNode {
  return (
    <div className="lb-sec">
      <h3>{STEER.added}</h3>
      {added.length === 0 ? (
        <p>{STEER.none}</p>
      ) : (
        <ul className="lb-steer-added">
          {added.map(({ id, ...item }) => (
            <AddedItem key={id} {...item} />
          ))}
        </ul>
      )}
    </div>
  );
}

function Round({ queued }: Pick<Extract<Now, { kind: "round" }>, "queued">): ReactNode {
  return queued.length === 0 ? (
    <p>{STEER.none}</p>
  ) : (
    <ul className="lb-list">
      {queued.map(({ id, title }) => (
        <li key={id}>
          <Prose text={title} />
        </li>
      ))}
    </ul>
  );
}

function Details({ now }: { readonly now: Now }): ReactNode {
  switch (now.kind) {
    case "waiting":
      return <DetailNotice load={now.load} />;
    case "round":
      return <Round queued={now.queued} />;
    case "theme":
      return (
        <>
          <Added added={now.added} />
          <Criteria criteria={now.criteria} />
        </>
      );
  }
}

type NowProps = { readonly now: Now; readonly target: SteerTarget };

const nameOf = ({ kind }: Now): string => (kind === "round" ? STEER.queued : STEER.now);

function State({ target }: Pick<NowProps, "target">): ReactNode {
  return target.mark === null ? null : (
    <StatusMark tone={target.mark.tone} icon={markIcon(target.mark.kind)}>
      {targetStateText(target)}
    </StatusMark>
  );
}

/** 選んだ宛先のいま。書く前に、前に足した指定と条件を確かめるため */
export function SteerNow({ now, target }: NowProps): ReactNode {
  return (
    <section className="lb-steer-now">
      <h2>{nameOf(now)}</h2>
      <State target={target} />
      <Details now={now} />
    </section>
  );
}

/** 会話の上に畳んで置く形。閉じたままでも、様子とどのループの物かが読める */
export function SteerNowFold({ now, target, place }: NowProps & Pick<SteerView, "place">): ReactNode {
  return (
    <div className="lb-talk-now">
      <Collapsible
        defaultIsOpen={false}
        trigger={
          <span className="lb-talk-now-head">
            <span className="lb-talk-now-name">{nameOf(now)}</span>
            {now.kind === "round" && <span>{countText(now.queued.length)}</span>}
            <State target={target} />
            {place !== null && <span className="lb-sup">{drawerCrumb(place)}</span>}
          </span>
        }
      >
        <div className="lb-talk-now-body">
          <Details now={now} />
        </div>
      </Collapsible>
    </div>
  );
}

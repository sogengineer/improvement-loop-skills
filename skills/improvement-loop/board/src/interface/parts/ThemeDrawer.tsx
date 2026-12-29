import { Button } from "@astryxdesign/core/Button";
import { Drawer } from "@astryxdesign/core/Drawer";
import { Icon } from "@astryxdesign/core/Icon";
import { Link } from "@astryxdesign/core/Link";
import type { ReactNode } from "react";
import type { Item } from "@/domain/route";
import { DRAWER_WIDTH, THEME_DRAWER_WIDTH } from "@/domain/screen-size";
import type { Draft, SendRequest } from "@/domain/sending";
import type { DrawerView, EscalationAsk, Panel, QuestionAsk, ThemeBody } from "@/domain/views/drawer.view";
import { useCopy } from "@/interface/app/CopyContext";
import { CLOSE_ICON, FAILED_ICON, markIcon, SENT_ICONS } from "@/interface/copy/ui-icons";
import { Criteria } from "@/interface/parts/Criteria";
import { DetailNotice } from "@/interface/parts/DetailNotice";
import { EscalationPanel } from "@/interface/parts/EscalationPanel";
import { HandoffPanel } from "@/interface/parts/HandoffPanel";
import { WindowLanguage } from "@/interface/parts/LanguageSwitch";
import { PrLink } from "@/interface/parts/PrLink";
import { Prose } from "@/interface/parts/Prose";
import { QuestionPanel } from "@/interface/parts/QuestionPanel";
import { QuitSection } from "@/interface/parts/QuitSection";
import { RouteMap } from "@/interface/parts/RouteMap";
import { SendNote } from "@/interface/parts/SendNote";
import { StaleNote } from "@/interface/parts/StaleNote";
import { StatusMark } from "@/interface/parts/StatusMark";
import { TextList } from "@/interface/parts/TextList";

/** 新設: 引き出しから出る操作の組。状態を持つ根が結ぶ（流用しない） */
export type DrawerMoves = {
  readonly onClose: () => void;
  readonly onClosed: (dialog: Element) => void;
  readonly onDraft: (key: string, draft: Draft) => void;
  readonly onSend: (request: SendRequest, item: Item) => void;
  readonly onConfirm: (turn: string | null) => void;
  readonly onReload: () => void;
};

type Ask = QuestionAsk | EscalationAsk;

const TITLE_ID = "lb-drawer-title";

type BodyProps = {
  readonly view: DrawerView;
  readonly opened: string;
  readonly answering: boolean;
  readonly confirming: string | null;
  readonly moves: DrawerMoves;
  readonly stale: string | null;
};

/** 送るボタンが送る中身。案が読めない問いと、案に無い値を選んだ問いは送らない */
function requestOf(ask: Ask): SendRequest | null {
  const { lane, at } = ask;
  if (ask.kind === "escalation") {
    return { kind: "instruct", instruction: "retry", lane, at };
  }
  const { question, choice, text } = ask;
  return question.choices.some((c) => c.id === choice)
    ? { kind: "answer", lane, at, question: question.id, choice, text }
    : null;
}

function SendFooter({ ask, moves }: { readonly ask: Ask; readonly moves: DrawerMoves }): ReactNode {
  const { UI } = useCopy();
  if (ask.kind === "question" && ask.question.choices.length === 0) {
    return <Button variant="primary" size="lg" label={UI.reload} onClick={moves.onReload} />;
  }
  const request = requestOf(ask);
  const { busy, failed } = ask.send;
  const sending = busy === "abandon" ? UI.sendingQuit : UI.sending;
  return (
    <>
      <Button
        className="lb-primary"
        variant="primary"
        size="lg"
        label={ask.kind === "question" ? UI.sendAnswer : UI.retry}
        isLoading={busy !== null && busy !== "abandon"}
        isDisabled={busy !== null || request === null}
        onClick={() => {
          if (request !== null) {
            moves.onSend(request, ask.item);
          }
        }}
      />
      <SendNote sending={busy === null ? null : sending} failed={failed} />
    </>
  );
}

function SentFooter({ view, onClose }: { readonly view: DrawerView; readonly onClose: () => void }): ReactNode {
  const { nextText, UI } = useCopy();
  return view.next === null ? (
    <Button className="lb-primary" variant="primary" size="lg" label={UI.backToBoard} onClick={onClose} />
  ) : (
    <Button className="lb-primary" variant="primary" size="lg" label={nextText(view.next.left)} href={view.next.href} />
  );
}

function Footer({ view, answering, moves }: Pick<BodyProps, "view" | "answering" | "moves">): ReactNode {
  const { panel, elsewhere } = view;
  if (panel === null || (panel.kind !== "sent" && (!answering || elsewhere !== null))) {
    return null;
  }
  return (
    <footer className="lb-drawer-foot">
      {panel.kind === "sent" ? (
        <SentFooter view={view} onClose={moves.onClose} />
      ) : (
        <SendFooter ask={panel} moves={moves} />
      )}
    </footer>
  );
}

function Quit({
  ask,
  view,
  confirming,
  moves,
}: Pick<BodyProps, "view" | "confirming" | "moves"> & { readonly ask: Ask }): ReactNode {
  return (
    <QuitSection
      quit={ask.quit}
      title={view.title}
      status={ask.quitSend}
      confirming={confirming === ask.turnKey}
      onConfirm={(open) => {
        moves.onConfirm(open ? ask.turnKey : null);
      }}
      onAbandon={() => {
        moves.onSend({ kind: "instruct", instruction: "abandon", lane: ask.lane, at: ask.at }, ask.item);
      }}
    />
  );
}

type PanelProps = Omit<BodyProps, "stale" | "opened"> & { readonly panel: Panel };

/** 送った後は結果の1行だけ。問いとエスカレーションは中身とやめる操作 */
function PanelBody({ panel, ...props }: PanelProps): ReactNode {
  const { SENT_OUTCOMES } = useCopy();
  const { answering, moves } = props;
  if (panel.kind === "sent") {
    if (panel.outcome === "gone") {
      return null;
    }
    return (
      <div className="lb-q" role="status">
        <h2>
          <StatusMark tone={panel.outcome === "waiting" ? "mute" : "done"} icon={SENT_ICONS[panel.outcome]}>
            {SENT_OUTCOMES[panel.outcome]}
          </StatusMark>
        </h2>
      </div>
    );
  }
  const readable = panel.kind === "escalation" || panel.question.choices.length > 0;
  return (
    <div className="lb-q">
      {panel.kind === "question" ? (
        <QuestionPanel
          ask={panel}
          answering={answering}
          headRef={keepFocus}
          onEdit={(choice, text) => {
            moves.onDraft(panel.draftKey, { choice, text });
          }}
        />
      ) : (
        <EscalationPanel ask={panel} headRef={keepFocus} />
      )}
      {answering && readable && <Quit {...props} ask={panel} />}
    </div>
  );
}

function MergeLine({ merge }: { readonly merge: DrawerView["merge"] }): ReactNode {
  const { stateText } = useCopy();
  return merge === null || merge.mark.kind === "rescheduled" || merge.mark.kind === "redoing" ? null : (
    <div className="lb-end">
      <StatusMark tone={merge.mark.tone} icon={markIcon(merge.mark.kind)}>
        {stateText(merge.mark.kind)}
      </StatusMark>
      <PrLink number={merge.number} url={merge.url} full />
    </div>
  );
}

function Purpose({ why, criteria }: Pick<Extract<ThemeBody, { kind: "ok" }>, "why" | "criteria">): ReactNode {
  const { UI } = useCopy();
  return why.length === 0 && criteria?.length === 0 ? null : (
    <div className="lb-purpose">
      {why.length > 0 && (
        <div className="lb-sec">
          <h3>{UI.purpose}</h3>
          {why.length === 1 ? (
            why.map((text) => <Prose key={UI.purpose} text={text} />)
          ) : (
            <TextList items={why} whole />
          )}
        </div>
      )}
      <Criteria criteria={criteria} />
    </div>
  );
}

/** 左の列。道の図と、要求の「なぜ」と条件 */
function MainColumn({ body, merge }: { readonly body: ThemeBody; readonly merge: DrawerView["merge"] }): ReactNode {
  const { UI } = useCopy();
  return (
    <div className="lb-drawer-main">
      <div className="lb-route-sec">
        {body.kind === "ok" ? (
          <>
            <p className="lb-sup">{UI.routeHint}</p>
            <RouteMap view={body.route} />
          </>
        ) : (
          <DetailNotice load={body.load} />
        )}
        <MergeLine merge={merge} />
      </div>
      {body.kind === "ok" && <Purpose why={body.why} criteria={body.criteria} />}
    </div>
  );
}

function BackToAsk({ href }: { readonly href: string }): ReactNode {
  const { UI } = useCopy();
  return (
    <div className="lb-elsewhere">
      <p>{UI.elsewhere}</p>
      <Link className="lb-stop-link" href={href} type="inherit" color="inherit" hasUnderline>
        {UI.backToAsk}
      </Link>
    </div>
  );
}

function StopHandoff({
  view,
  body,
  asking,
}: {
  readonly view: DrawerView;
  readonly body: ThemeBody;
  readonly asking: boolean;
}): ReactNode {
  const { UI } = useCopy();
  if (body.kind !== "ok") {
    return null;
  }
  return body.handoff === null ? (
    <p>{UI.notStarted}</p>
  ) : (
    <HandoffPanel view={body.handoff} merge={view.merge} place={view.href} asking={asking} headRef={keepFocus} />
  );
}

/** 右の列。今のステップの問いか、別の駅から戻る案内と、選んだ駅の受け渡し */
function SideColumn({
  body,
  asking,
  ...props
}: BodyProps & { readonly body: ThemeBody; readonly asking: boolean }): ReactNode {
  const { view, moves } = props;
  const { panel, elsewhere } = view;
  return (
    <div className="lb-drawer-side">
      {elsewhere !== null && <BackToAsk href={elsewhere} />}
      {elsewhere === null && panel !== null && <PanelBody {...props} moves={moves} panel={panel} />}
      <StopHandoff view={view} body={body} asking={asking} />
    </div>
  );
}

/** どの中身が出ていても、引き出しの一番上で、記録されなかったことを知らせる */
function Unrecorded({ kind }: { readonly kind: DrawerView["unrecorded"] }): ReactNode {
  const { UNRECORDED } = useCopy();
  return kind === null ? null : (
    <div className="lb-drawer-alert" role="alert">
      <StatusMark tone="stopped" icon={FAILED_ICON}>
        {UNRECORDED[kind]}
      </StatusMark>
    </div>
  );
}

/** 中身が替わると焦点の先が消えて外へ落ちる。書いている字から奪わないよう、外にあるときだけ移す */
export function keepFocus(title: HTMLElement | null): void {
  const dialog = title?.closest("dialog");
  if (dialog?.open === true && !dialog.contains(dialog.ownerDocument.activeElement)) {
    title?.focus();
  }
}

/** 題の key。要求・問い・送った結果のどれかが替われば作り直し、焦点を確かめ直す。駅だけの移りでは作り直さない */
function contentKey(opened: string, { panel }: DrawerView): string {
  return JSON.stringify([opened, panel?.kind === "sent" ? panel.outcome : panel?.turnKey]);
}

function Contents(props: BodyProps): ReactNode {
  const { drawerCrumb, roundLabel, STEER, UI } = useCopy();
  const { view, moves, opened } = props;
  const { body, panel } = view;
  const asking = panel !== null && panel.kind !== "sent" && view.elsewhere === null;
  return (
    <div className="lb-drawer" data-columns={body !== null}>
      <header className="lb-drawer-head">
        <div className="lb-drawer-title">
          <p className="lb-sup">{drawerCrumb(view.place)}</p>
          <h2 key={contentKey(opened, view)} ref={keepFocus} id={TITLE_ID} tabIndex={-1} data-autofocus>
            {view.title === null ? roundLabel(view.round) : <Prose text={view.title} />}
          </h2>
        </div>
        <div className="lb-drawer-acts">
          <WindowLanguage />
          {props.answering && view.steer !== null && (
            <Button className="lb-outline" size="lg" label={STEER.openTheme} href={view.steer} />
          )}
          <Button
            variant="ghost"
            size="lg"
            label={UI.close}
            icon={<Icon icon={CLOSE_ICON} size="sm" />}
            onClick={moves.onClose}
          />
        </div>
      </header>
      <div className="lb-drawer-stale" role="status">
        {props.stale !== null && <StaleNote clock={props.stale} />}
      </div>
      <Unrecorded kind={view.unrecorded} />
      <div className="lb-drawer-body" data-ask={asking}>
        {body === null ? (
          panel !== null && <PanelBody {...props} panel={panel} />
        ) : (
          <>
            <MainColumn body={body} merge={view.merge} />
            <SideColumn key={opened} {...props} body={body} asking={asking} />
          </>
        )}
      </div>
      <Footer {...props} />
    </div>
  );
}

/** 部品に閉じ終わりの口が無い。閉じ切る前は後ろに焦点を当てられず、部品が焦点を戻した後に動かす */
const watchClose =
  (onClosed: DrawerMoves["onClosed"]) =>
  (dialog: HTMLDialogElement | null): (() => void) | undefined => {
    if (dialog === null) {
      return;
    }
    const closed = (): void => {
      queueMicrotask(() => {
        onClosed(dialog);
      });
    };
    dialog.addEventListener("close", closed);
    return () => {
      dialog.removeEventListener("close", closed);
    };
  };

/** テーマの中身の引き出し。閉じるのは戻る・Esc・外側・「閉じる」。閉じ終えたら焦点を元のカードへ戻せるように知らせる */
export function ThemeDrawer({
  view,
  opened,
  answering,
  confirming,
  moves,
  stale,
}: Omit<BodyProps, "view"> & { readonly view: DrawerView | null }): ReactNode {
  const { roundLabel, UI } = useCopy();
  const named = view === null ? {} : { "aria-labelledby": TITLE_ID };
  return (
    <Drawer
      isOpen={view !== null}
      label={view === null ? UI.brand : roundLabel(view.round)}
      {...named}
      width={view === null || view.body === null ? DRAWER_WIDTH : THEME_DRAWER_WIDTH}
      padding={0}
      experimental={{ isFullWidthOnMobile: true }}
      onOpenChange={(open) => {
        if (!open) {
          moves.onClose();
        }
      }}
      ref={watchClose(moves.onClosed)}
    >
      {view !== null && (
        <Contents
          view={view}
          opened={opened}
          answering={answering}
          confirming={confirming}
          moves={moves}
          stale={stale}
        />
      )}
    </Drawer>
  );
}

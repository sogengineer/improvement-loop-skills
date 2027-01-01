import { Button } from "@astryxdesign/core/Button";
import { Collapsible } from "@astryxdesign/core/Collapsible";
import { Icon } from "@astryxdesign/core/Icon";
import { SegmentedControl, SegmentedControlItem } from "@astryxdesign/core/SegmentedControl";
import { type ReactNode, useRef } from "react";
import type { MakeAction, MakeAsk, MakeBoard, MakeNote } from "@/domain/make";
import { flatOrder, type OrderEdits } from "@/domain/make-order";
import { itemKey } from "@/domain/sending";
import type { VideoAction, VideoAsk } from "@/domain/video";
import type { MakeAct, MakeProgress, MakeStop, MakeView } from "@/domain/views/make.view";
import type { VideoView } from "@/domain/views/video.view";
import { useCopy } from "@/interface/app/CopyContext";
import { DONE_ICON, FAILED_ICON, LATER_ICON, NOW_ICON, VIDEO_ICON } from "@/interface/copy/ui-icons";
import { MadeNotes } from "@/interface/parts/MadeNotes";
import { MadeScenes } from "@/interface/parts/MadeScenes";
import { MakeBrief } from "@/interface/parts/MakeBrief";
import { MakeDropDialog } from "@/interface/parts/MakeDropDialog";
import { MakeNeeds } from "@/interface/parts/MakeNeeds";
import { MakeOrderDialog, sendable, startAsk } from "@/interface/parts/MakeOrderDialog";
import { Prose } from "@/interface/parts/Prose";
import { StatusMark } from "@/interface/parts/StatusMark";

/** 新設: 解説動画を作る欄から出る操作。needsSeen は閉じた足りない物の知らせ（流用しない） */
export type MakeMoves = {
  readonly onMake: (ask: MakeAsk) => void;
  readonly onMakeScreen: (action: MakeAction) => void;
  readonly needsSeen: MakeNote | null;
  readonly onNeedsSeen: (note: MakeNote) => void;
};

/** 新設: 欄が受ける値（流用しない） */
export type MakePanelProps = {
  readonly view: MakeView;
  readonly make: MakeBoard;
  readonly video: VideoView | null;
  readonly moves: MakeMoves;
  readonly onVideo: (ask: VideoAsk) => void;
  readonly onVideoScreen: (action: VideoAction) => void;
};

/** 付ける手順の見直しの窓へ、できた動画の番号を渡す。作り直しが止まっていれば、先に作りかけを消す */
function attach({ view, make, video, moves, onVideo }: MakePanelProps): void {
  const made = make.data?.made;
  if (made === null || made === undefined || view.body.kind !== "made") {
    return;
  }
  const { item, number, repo, id } = view;
  const replacing = video?.kind === "panel" && video.attach === "replace";
  const follow: VideoAsk = { act: "chooseMade", item, number, repo, replacing, id: made.id };
  if (view.body.attach === "confirmStop") {
    moves.onMakeScreen({ type: "makeDialog", dialog: { kind: "attachStopped", item, id, follow } });
  } else {
    onVideo(follow);
  }
}

/** 注文の窓を開き、声の一覧を読む */
function openOrder({ view, moves }: MakePanelProps): void {
  const { item, number } = view;
  moves.onMakeScreen({ type: "makeDialog", dialog: { kind: "order", item, number } });
  moves.onMake({ item, act: "voices" });
}

const ACTS: Readonly<Record<Exclude<MakeAct, "open">, (props: MakePanelProps) => void>> = {
  ask: ({ view, moves }) => {
    moves.onMake({ item: view.item, number: view.number, order: sendable(view.form.order), act: "ask" });
  },
  customize: openOrder,
  reorder: openOrder,
  reselect: openOrder,
  continue: ({ view, moves }) => {
    moves.onMake({ item: view.item, number: view.number, id: view.id, act: "continue" });
  },
  stop: ({ view, moves }) => {
    moves.onMakeScreen({ type: "makeDialog", dialog: { kind: "stop", item: view.item, id: view.id } });
  },
  drop: ({ view, moves }) => {
    moves.onMakeScreen({ type: "makeDialog", dialog: { kind: "drop", item: view.item, id: view.id } });
  },
  attach,
};

/** 作っている間の「消す」は、止めることでもあるので「やめる」と呼ぶ */
function useActLabel(act: MakeAct, view: MakeView): string {
  const { MAKE } = useCopy();
  return act === "drop" && view.body.kind === "working" ? MAKE.dropWorking : MAKE[act];
}

/** 要求のリンクは PR を持たないので、移る前に動画の PR を選んでおく */
function OpenButton({ view, onVideoScreen }: Pick<MakePanelProps, "view" | "onVideoScreen">): ReactNode {
  const { MAKE } = useCopy();
  if (view.body.kind !== "other" || view.body.open === null) {
    return null;
  }
  const {
    number,
    open: { item, href },
  } = view.body;
  return (
    <Button
      className="lb-outline"
      size="lg"
      label={MAKE.open}
      href={href}
      onClick={() => {
        onVideoScreen({ type: "videoSelected", item, number });
      }}
    />
  );
}

function ActButton({ act, ...props }: MakePanelProps & { readonly act: Exclude<MakeAct, "open"> }): ReactNode {
  const { view } = props;
  const label = useActLabel(act, view);
  const blocked = act === "ask" && view.form.faults.length > 0;
  return (
    <Button
      className={act === "drop" ? "lb-danger" : "lb-outline"}
      size="lg"
      label={label}
      {...(act === "ask" || act === "attach" ? { icon: <Icon icon={VIDEO_ICON} size="sm" /> } : {})}
      isDisabled={view.busy || blocked}
      onClick={() => {
        ACTS[act](props);
      }}
    />
  );
}

function Acts(props: MakePanelProps): ReactNode {
  return (
    <div className="lb-video-acts">
      {props.view.acts.map((act) =>
        act === "open" ? <OpenButton key={act} {...props} /> : <ActButton key={act} act={act} {...props} />,
      )}
    </div>
  );
}

type StepState = "done" | "now" | "later";

const STEP_ICONS = { done: DONE_ICON, now: NOW_ICON, later: LATER_ICON } as const;

const stepState = (at: number, row: number): StepState => {
  if (at === row) {
    return "now";
  }
  return at < row ? "done" : "later";
};

function Step({ step, state }: { readonly step: string; readonly state: StepState }): ReactNode {
  const { MAKE_STEP_STATES } = useCopy();
  return (
    <li {...(state === "now" ? { "aria-current": "step" as const } : {})}>
      <StatusMark tone={state === "now" ? "now" : "mute"} icon={STEP_ICONS[state]}>
        {step}
      </StatusMark>
      <span className="lb-make-sub">{MAKE_STEP_STATES[state]}</span>
    </li>
  );
}

function Steps({ row }: Pick<MakeProgress, "row">): ReactNode {
  const { MAKE_STEPS } = useCopy();
  if (row === null) {
    return null;
  }
  return (
    <ol className="lb-make-steps">
      {MAKE_STEPS.map((step, at) => (
        <Step key={step} step={step} state={stepState(at, row)} />
      ))}
    </ol>
  );
}

function Working({ progress, title }: { readonly progress: MakeProgress; readonly title: string }): ReactNode {
  const { MAKE, LIST_JOIN, makeMinutesText } = useCopy();
  const { minutes, row } = progress;
  return (
    <>
      <div role="status">
        <StatusMark tone="now" icon={NOW_ICON}>
          {minutes === null ? title : `${title}${LIST_JOIN}${makeMinutesText(minutes)}`}
        </StatusMark>
      </div>
      <Steps row={row} />
      <p className="lb-make-sub">{MAKE.asksNothing}</p>
    </>
  );
}

function Stopped({ stop, title }: { readonly stop: MakeStop | null; readonly title: string }): ReactNode {
  const { makeFailureText } = useCopy();
  return (
    <div role="alert">
      <StatusMark tone="stopped" icon={FAILED_ICON}>
        {title}
      </StatusMark>
      {stop !== null && (
        <>
          <p>{makeFailureText(stop.kind)}</p>
          <Prose text={stop.message} />
        </>
      )}
    </div>
  );
}

function JobOrder({ make }: Pick<MakePanelProps, "make">): ReactNode {
  const { MAKE } = useCopy();
  const job = make.data?.next ?? make.data?.made;
  if (job === null || job === undefined) {
    return null;
  }
  return (
    <Collapsible defaultIsOpen={false} trigger={<span className="lb-make-summary">{MAKE.orderSummary}</span>}>
      <MakeBrief order={flatOrder(job.order)} origins={null} faults={[]} />
    </Collapsible>
  );
}

type Made = Extract<MakeView["body"], { kind: "made" }>;

/** できた動画と、違う所・決めたこと・場面。ブラウザ版はここで見る */
function MadeVideo({ body }: { readonly body: Made }): ReactNode {
  const { MAKE } = useCopy();
  const player = useRef<HTMLVideoElement>(null);
  return (
    <>
      <StatusMark tone="done" icon={DONE_ICON}>
        {MAKE.madeReady}
      </StatusMark>
      {body.headMoved && (
        <div role="status">
          <StatusMark tone="ask" icon={FAILED_ICON}>
            {MAKE.headMoved}
          </StatusMark>
        </div>
      )}
      <video
        key={body.src}
        ref={player}
        className="lb-video-player"
        data-wide=""
        controls
        preload="metadata"
        src={body.src}
        aria-label={MAKE.player}
      >
        <track kind="captions" />
      </video>
      <MadeNotes notes={body.notes} />
      <MadeScenes scenes={body.notes.scenes} player={player} />
    </>
  );
}

function Body(props: MakePanelProps): ReactNode {
  const { MAKE, makeOtherText } = useCopy();
  const { view, make } = props;
  const { body } = view;
  const origin = (field: string) => view.form.rows.find((row) => row.field === field)?.origin ?? "auto";
  switch (body.kind) {
    case "idle":
      return (
        <>
          <MakeBrief order={flatOrder(view.form.order)} origins={origin} faults={view.form.faults} />
          <p className="lb-make-sub">{MAKE.cost}</p>
        </>
      );
    case "other":
      return (
        <>
          <p>{makeOtherText(body.repo, body.number)}</p>
          <p className="lb-make-sub">{MAKE.holdsOne}</p>
        </>
      );
    case "blocked":
      return <p>{MAKE[body.why]}</p>;
    case "working":
      return (
        <>
          <Working progress={body.progress} title={MAKE.working} />
          <JobOrder make={make} />
        </>
      );
    case "stopped":
      return (
        <>
          <Stopped stop={body.stop} title={MAKE.stopped} />
          <JobOrder make={make} />
        </>
      );
    case "made":
      return (
        <>
          {body.progress !== null && <Working progress={body.progress} title={MAKE.remaking} />}
          {make.data?.status === "remakeStopped" && <Stopped stop={body.stop} title={MAKE.remakeStopped} />}
          {body.unfinished && <JobOrder make={make} />}
          <MadeVideo body={body} />
        </>
      );
  }
}

/** 送って通らなかった理由。足りない物は窓で出す */
function Note({ note }: { readonly note: MakeNote | null }): ReactNode {
  const { MAKE_REFUSALS, sendFailure } = useCopy();
  if (note === null || note.kind === "needs") {
    return null;
  }
  return (
    <div role="alert">
      <StatusMark tone="stopped" icon={FAILED_ICON}>
        {note.kind === "refused" ? MAKE_REFUSALS[note.why] : sendFailure(note.result)}
      </StatusMark>
    </div>
  );
}

/** 欄の窓。欄の中に置くと、下に固定した操作の欄の下に隠れる要素として数えられる */
export function MakeWindows({
  view,
  make,
  summary,
  moves,
}: Pick<MakePanelProps, "view" | "make" | "moves"> & { readonly summary: string }): ReactNode {
  const { item, number, note } = view;
  const dialog = make.dialog !== null && itemKey(make.dialog.item) === itemKey(item) ? make.dialog : null;
  const close = (): void => {
    moves.onMakeScreen({ type: "makeDialog", dialog: null });
  };
  const needs = note?.kind === "needs" && note !== moves.needsSeen ? note : null;
  return (
    <>
      <MakeOrderDialog
        isOpen={dialog?.kind === "order" && dialog.number === number}
        onClose={close}
        view={view}
        make={make}
        summary={summary}
        onEdit={(edits: OrderEdits) => {
          moves.onMakeScreen({ type: "makeEdited", item, number, edits });
        }}
        onMake={moves.onMake}
      />
      <MakeDropDialog
        asked={dialog === null || dialog.kind === "order" ? null : dialog}
        onMake={moves.onMake}
        onClose={close}
      />
      <MakeNeeds
        note={needs}
        onRecheck={() => {
          moves.onMake(startAsk(view));
        }}
        onClose={() => {
          if (needs !== null) {
            moves.onNeedsSeen(needs);
          }
        }}
      />
    </>
  );
}

/** 解説動画を作る欄。children は、手元の MP4 を付ける今の操作 */
export function MakePanel({ children, ...props }: MakePanelProps & { readonly children?: ReactNode }): ReactNode {
  const { MAKE, repoPrText } = useCopy();
  const { view, onVideoScreen } = props;
  return (
    <section className="lb-video lb-make">
      <h3>{MAKE.heading}</h3>
      {view.choices.length > 0 && (
        <SegmentedControl
          size="sm"
          label={MAKE.heading}
          value={String(view.number)}
          onChange={(value) => {
            onVideoScreen({ type: "videoSelected", item: view.item, number: Number(value) });
          }}
        >
          {view.choices.map((number) => (
            <SegmentedControlItem key={number} value={String(number)} label={repoPrText({ repo: null, number })} />
          ))}
        </SegmentedControl>
      )}
      <Body {...props} />
      <Acts {...props} />
      <Note note={view.note} />
      {children}
    </section>
  );
}

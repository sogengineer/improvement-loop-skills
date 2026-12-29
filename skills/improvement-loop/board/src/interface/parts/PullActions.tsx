import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import type { ReactNode } from "react";
import type { Change, PullAct } from "@/domain/changes";
import type { PullView } from "@/domain/views/pull.view";
import type { PullActs } from "@/domain/views/pull-acts.view";
import { useCopy } from "@/interface/app/CopyContext";
import type { Copy } from "@/interface/copy/ui-copy";
import { APPROVE_ICON, FAILED_ICON, MERGE_ICON } from "@/interface/copy/ui-icons";
import type { DoneMoves } from "@/interface/parts/DoneList";
import { StatusMark } from "@/interface/parts/StatusMark";

/** 新設: 題の下と下の欄が受ける値。why は画面にある理由の1文の id を PullPane が渡す（流用しない） */
export type PullActionsProps = {
  readonly acts: PullView["acts"];
  readonly why: string;
  readonly picking: boolean;
  readonly onChange: DoneMoves["onChange"];
  readonly onAsk: DoneMoves["onAsk"];
  readonly solve: PullView["solve"];
  readonly onSolve: DoneMoves["onSolve"];
};

/** 新設: ボタン1つの見せ方（流用しない） */
type Face = {
  readonly main: boolean;
  readonly enabled: boolean;
  readonly loading: boolean;
  readonly why: string | undefined;
};

/** 押せない物も消さない。主でない輪郭だけの形は、押せるときだけ当てる。送っている間の物は淡くしない */
function faceOf({ main, enabled, loading, why }: Face) {
  return {
    size: "lg",
    variant: main ? "primary" : "secondary",
    ...(!main && (enabled || loading) ? { className: "lb-outline" } : {}),
    isDisabled: !(enabled || loading),
    isLoading: loading,
    ...(enabled || loading || why === undefined ? {} : { "aria-describedby": why }),
  } as const;
}

const approveText = ({ act, undrafts }: PullActs["approve"], Ui: Copy["UI"]): string => {
  if (act === "withdraw") {
    return Ui.withdraw;
  }
  return undrafts ? Ui.approveUndraft : Ui.approve;
};

/** 新設: 押す部品が受ける、操作の値と理由の id（流用しない） */
type Pressed = Pick<PullActionsProps, "onChange"> & { readonly acts: PullActs; readonly why: string | undefined };

const sendOf =
  ({ acts, onChange }: Pick<Pressed, "acts" | "onChange">) =>
  (act: PullAct): void => {
    onChange({ kind: "act", item: acts.item, act, pulls: acts.pulls } satisfies Change);
  };

/** 選択の欄が出ている間は、そこのマージだけを主にする */
function Acts({
  acts,
  picking,
  why,
  onChange,
  onAsk,
}: Pressed & Pick<PullActionsProps, "picking" | "onAsk">): ReactNode {
  const { mergeActText, UI } = useCopy();
  const { approve, merge, sending } = acts;
  const send = sendOf({ acts, onChange });
  return (
    <div className="lb-pull-merge">
      <Button
        {...faceOf({
          main: acts.main === "approve",
          enabled: approve.enabled,
          loading: sending === "approve" || sending === "withdraw",
          why,
        })}
        label={approveText(approve, UI)}
        icon={<Icon icon={APPROVE_ICON} size="sm" />}
        onClick={() => {
          send(approve.act);
        }}
      />
      <Button
        {...faceOf({ main: acts.main === "merge" && !picking, enabled: merge.enabled, loading: false, why })}
        label={mergeActText(merge.row.prs.length)}
        icon={<Icon icon={MERGE_ICON} size="sm" />}
        onClick={() => {
          onAsk([merge.row]);
        }}
      />
    </div>
  );
}

function Draft({ acts, why, onChange }: Pressed): ReactNode {
  const { UI } = useCopy();
  const { draft, sending } = acts;
  const send = sendOf({ acts, onChange });
  return (
    <Button
      {...faceOf({ main: false, enabled: draft.enabled, loading: sending === "ready" || sending === "draft", why })}
      label={draft.act === "ready" ? UI.ready : UI.redraft}
      onClick={() => {
        send(draft.act);
      }}
    />
  );
}

function reasonOf(acts: PullView["acts"]): { readonly id: keyof Copy["ACT_WHYS"] } | null {
  if (acts === "appOnly") {
    return { id: acts };
  }
  const why = acts?.why ?? null;
  return why === null ? null : { id: why };
}

/** コンフリクトの理由の欄。右に、解消の窓を開くボタンを置く */
function Conflicted({
  solve,
  why,
  onSolve,
}: Pick<PullActionsProps, "onSolve"> & {
  readonly solve: NonNullable<PullView["solve"]>;
  readonly why: string | undefined;
}): ReactNode {
  const { ACT_WHYS, SOLVE } = useCopy();
  return (
    <div className="lb-pull-why" data-why="conflict">
      <span id={why}>{solve.soon ? `${ACT_WHYS.conflict}${SOLVE.soonNote}` : ACT_WHYS.conflict}</span>
      <Button
        className="lb-solve-open"
        size="lg"
        label={SOLVE.open}
        onClick={() => {
          onSolve(solve.item);
        }}
      />
    </div>
  );
}

/** 中身の題の下。children は書かない操作のボタンとリンク。ブラウザ版はアプリでできることを1文で出す */
export function PullTools({
  acts,
  why,
  onChange,
  children,
}: Pick<PullActionsProps, "acts" | "why" | "onChange"> & { readonly children: ReactNode }): ReactNode {
  const { ACT_WHYS } = useCopy();
  const reason = reasonOf(acts);
  const held = acts === "appOnly" ? null : acts;
  return (
    <>
      <div className="lb-pull-actions">
        {held !== null && <Draft acts={held} why={reason === null ? undefined : why} onChange={onChange} />}
        {children}
      </div>
      {acts === "appOnly" && (
        <p className="lb-pull-why" data-why={acts}>
          {ACT_WHYS[acts]}
        </p>
      )}
    </>
  );
}

/** コンフリクトの理由は解消の欄が持ち、ほかの理由は1文で出す */
function Reasons({
  acts,
  why,
  solve,
  onSolve,
}: Pick<PullActionsProps, "acts" | "why" | "solve" | "onSolve">): ReactNode {
  const { ACT_WHYS } = useCopy();
  const reason = reasonOf(acts);
  const inSolve = solve !== null && reason?.id === "conflict";
  return (
    <>
      {solve !== null && <Conflicted solve={solve} why={inSolve ? why : undefined} onSolve={onSolve} />}
      {acts !== "appOnly" && reason !== null && !inSolve && (
        <p className="lb-pull-why" id={why} data-why={reason.id}>
          {ACT_WHYS[reason.id]}
        </p>
      )}
    </>
  );
}

function Failed({ failed }: Pick<PullActs, "failed">): ReactNode {
  const { changeFailureText } = useCopy();
  return (
    failed !== null && (
      <div role="alert">
        <StatusMark tone="stopped" icon={FAILED_ICON}>
          {changeFailureText(failed)}
        </StatusMark>
      </div>
    )
  );
}

/** 中身の下に固定する欄。操作もコンフリクトも無い要求では、欄そのものを出さない */
export function PullFoot({ acts, why, picking, solve, onChange, onAsk, onSolve }: PullActionsProps): ReactNode {
  const held = acts === "appOnly" ? null : acts;
  if (held === null && solve === null) {
    return null;
  }
  const id = reasonOf(acts) === null ? undefined : why;
  return (
    <footer className="lb-pull-foot">
      <Reasons acts={acts} why={why} solve={solve} onSolve={onSolve} />
      {held !== null && <Acts acts={held} picking={picking} why={id} onChange={onChange} onAsk={onAsk} />}
      {held !== null && <Failed failed={held.failed} />}
    </footer>
  );
}

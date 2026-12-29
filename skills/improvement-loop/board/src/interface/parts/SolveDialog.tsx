import { Button } from "@astryxdesign/core/Button";
import type { ReactNode } from "react";
import { type SolveView, showsSpots } from "@/domain/views/solve.view";
import { useCopy } from "@/interface/app/CopyContext";
import { FAILED_ICON } from "@/interface/copy/ui-icons";
import { BoardDialog } from "@/interface/parts/BoardDialog";
import { ConflictSpots } from "@/interface/parts/ConflictSpots";
import { StatusMark } from "@/interface/parts/StatusMark";

export type SolveMoves = { readonly onClose: () => void; readonly onTrust: (view: SolveView) => void };

type AskProps = SolveMoves & { readonly view: SolveView };

/** 焦点を先に閉じる側へ移す。押したボタンは返りの後に消えるので、そこに残すと焦点が迷子になる */
function Trust({ view, onTrust }: Pick<AskProps, "view" | "onTrust">): ReactNode {
  const { SOLVE } = useCopy();
  return (
    <Button
      size="lg"
      variant="primary"
      label={SOLVE.trust}
      isLoading={view.sending}
      onClick={(event) => {
        event.currentTarget.parentElement?.querySelector<HTMLElement>("[data-autofocus]")?.focus();
        onTrust(view);
      }}
    />
  );
}

/** 主のときだけ緑にし、ほかは輪郭だけにする */
const faceOf = (main: boolean) => (main ? ({ variant: "primary" } as const) : ({ className: "lb-outline" } as const));

function GitHubLinks({ github, main }: { readonly github: SolveView["github"]; readonly main: boolean }): ReactNode {
  const { repoPrText, SOLVE, UI } = useCopy();
  return github.map((link) => {
    const text = link.repo === null ? SOLVE.fixOnGitHub : `${UI.gitHub} ${repoPrText(link)}`;
    return (
      <Button
        key={link.href}
        {...faceOf(main)}
        size="lg"
        label={`${text}${UI.newTab}`}
        href={link.href}
        target="_blank"
        rel="noopener noreferrer"
      >
        {text}
      </Button>
    );
  });
}

/** 主の操作を先に置く。閉じるボタンは同じ物を使い続け、様子が替わっても焦点を残す */
function Actions({ view, onTrust, onClose }: AskProps): ReactNode {
  const { SOLVE, UI } = useCopy();
  const { main } = view;
  const links =
    view.plan === "cleared" ? null : <GitHubLinks key="github" github={view.github} main={main === "github"} />;
  const close = (
    <Button
      key="close"
      size="lg"
      {...(main === "close" ? ({ variant: "primary" } as const) : {})}
      label={main === "trust" ? UI.cancel : UI.close}
      isDisabled={view.sending}
      data-autofocus
      onClick={onClose}
    />
  );
  const act =
    main === "trust" ? (
      <Trust key="act" view={view} onTrust={onTrust} />
    ) : (
      main === "turn" && <Button key="act" size="lg" variant="primary" label={SOLVE.attend} href={view.turnHref} />
    );
  return <div className="lb-confirm-actions">{main === "close" ? [close, links] : [act, links, close]}</div>;
}

function Ask(props: AskProps): ReactNode {
  const { sendFailure, solveLines, solveTitle } = useCopy();
  const { view } = props;
  return (
    <div className="lb-confirm lb-ask lb-solve">
      <h2>{solveTitle(view)}</h2>
      {solveLines(view).map((line) => (
        <p key={line}>{line}</p>
      ))}
      {showsSpots(view) && <ConflictSpots spots={view.spots} base={view.base} />}
      {view.failed !== null && view.plan === "resume" && (
        <div role="alert">
          <StatusMark tone="stopped" icon={FAILED_ICON}>
            {sendFailure(view.failed)}
          </StatusMark>
        </div>
      )}
      <Actions {...props} />
    </div>
  );
}

/** コンフリクトの解消の窓。再開を送っている間は、始まったかが分かるまで閉じない */
export function SolveDialog({ view, onClose, onTrust }: SolveMoves & { readonly view: SolveView | null }): ReactNode {
  const { solveTitle } = useCopy();
  const sending = view?.sending === true;
  return (
    <BoardDialog
      isOpen={view !== null}
      onOpenChange={(open) => {
        if (!(open || sending)) {
          onClose();
        }
      }}
      purpose={sending ? "required" : "form"}
      width={620}
      role="alertdialog"
      aria-label={view === null ? "" : solveTitle(view)}
    >
      {view !== null && <Ask view={view} onClose={onClose} onTrust={onTrust} />}
    </BoardDialog>
  );
}

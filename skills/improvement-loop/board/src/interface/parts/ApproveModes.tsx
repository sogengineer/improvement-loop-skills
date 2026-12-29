import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import { SegmentedControl, SegmentedControlItem } from "@astryxdesign/core/SegmentedControl";
import type { ReactNode } from "react";
import type { ApproveProject } from "@/domain/views/approve-modes.view";
import { useCopy } from "@/interface/app/CopyContext";
import { CLOSE_ICON, FAILED_ICON } from "@/interface/copy/ui-icons";
import { BoardDialog } from "@/interface/parts/BoardDialog";
import type { DoneMoves } from "@/interface/parts/DoneList";
import { StatusMark } from "@/interface/parts/StatusMark";

function Repo({
  repo,
  onChange,
}: {
  readonly repo: ApproveProject["repos"][number];
  readonly onChange: DoneMoves["onChange"];
}): ReactNode {
  const { APPROVE_MODE_NAMES, APPROVE_MODE_NOTES, changeFailureText } = useCopy();
  return (
    <li>
      <div className="lb-mode-line">
        <div className="lb-mode-text">
          <p className="lb-mode-name">{repo.id}</p>
          <p className="lb-sup">{APPROVE_MODE_NOTES[repo.mode]}</p>
        </div>
        <SegmentedControl
          label={repo.id}
          value={repo.mode}
          isDisabled={repo.sending}
          onChange={(value) => {
            onChange({ kind: "mode", repo: repo.id, approve: value === "required" ? "required" : "optional" });
          }}
        >
          <SegmentedControlItem value="required" label={APPROVE_MODE_NAMES.required} />
          <SegmentedControlItem value="optional" label={APPROVE_MODE_NAMES.optional} />
        </SegmentedControl>
      </div>
      {repo.failed !== null && (
        <div role="alert">
          <StatusMark tone="stopped" icon={FAILED_ICON}>
            {changeFailureText(repo.failed)}
          </StatusMark>
        </div>
      )}
    </li>
  );
}

/** 頭の行の設定のボタンと、リポジトリごとに Approve の要否を決める窓 */
export function ApproveModes({
  projects,
  open,
  onOpen,
  onChange,
}: {
  readonly projects: readonly ApproveProject[];
  readonly open: boolean;
  readonly onOpen: (open: boolean) => void;
  readonly onChange: DoneMoves["onChange"];
}): ReactNode {
  const { UI } = useCopy();
  return (
    <>
      <Button
        className="lb-outline lb-modes-open"
        size="lg"
        label={UI.approveModes}
        onClick={() => {
          onOpen(true);
        }}
      />
      <BoardDialog isOpen={open} onOpenChange={onOpen} width={640} aria-label={UI.approveModes}>
        <div className="lb-confirm lb-modes">
          <div className="lb-modes-head">
            <div>
              <h2>{UI.approveModes}</h2>
              <p className="lb-sup">{UI.approveModesNote}</p>
            </div>
            <Button
              size="lg"
              isIconOnly
              label={UI.close}
              icon={<Icon icon={CLOSE_ICON} size="sm" />}
              data-autofocus
              onClick={() => {
                onOpen(false);
              }}
            />
          </div>
          {projects.map((project) => (
            <section key={project.id}>
              <h3>{project.name}</h3>
              <ul className="lb-mode-list">
                {project.repos.map((repo) => (
                  <Repo key={repo.id} repo={repo} onChange={onChange} />
                ))}
              </ul>
            </section>
          ))}
          <p className="lb-sup">{UI.approveModesFoot}</p>
        </div>
      </BoardDialog>
    </>
  );
}

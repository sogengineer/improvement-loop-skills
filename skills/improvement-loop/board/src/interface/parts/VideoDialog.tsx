import { Button } from "@astryxdesign/core/Button";
import { type ReactNode, type SyntheticEvent, useId } from "react";
import { canAttach, type PlayedRange, type VideoDialogState } from "@/domain/video";
import { useCopy } from "@/interface/app/CopyContext";
import { BoardDialog } from "@/interface/parts/BoardDialog";
import { ConfirmDialog } from "@/interface/parts/ConfirmDialog";
import type { DoneMoves } from "@/interface/parts/DoneList";
import { Prose } from "@/interface/parts/Prose";
import { VideoNoteLine } from "@/interface/parts/VideoActions";

/** 新設: 確かめの窓が受ける値（流用しない） */
type Moves = Pick<DoneMoves, "onVideo" | "onVideoScreen">;
type Review = Extract<VideoDialogState, { kind: "review" }>;

const rangesOf = ({ played }: HTMLVideoElement): readonly PlayedRange[] =>
  Array.from({ length: played.length }, (_, i): PlayedRange => [played.start(i), played.end(i)]);

/** 見終えたかは再生した範囲で決めるので、動いた・止まった・終わったのたびに知らせる */
function Player({ dialog, onVideoScreen }: { readonly dialog: Review } & Pick<Moves, "onVideoScreen">): ReactNode {
  const { VIDEO } = useCopy();
  const report = ({ currentTarget }: SyntheticEvent<HTMLVideoElement>): void => {
    onVideoScreen({ type: "videoPlayed", ranges: rangesOf(currentTarget), duration: currentTarget.duration });
  };
  return (
    <video
      key={dialog.review.pick}
      className="lb-video-player"
      controls
      preload="metadata"
      src={`video.mp4?pick=${encodeURIComponent(dialog.review.pick)}`}
      aria-label={VIDEO.player}
      onTimeUpdate={report}
      onPause={report}
      onEnded={report}
      onError={() => {
        onVideoScreen({ type: "videoUnplayable" });
      }}
    >
      <track kind="captions" />
    </video>
  );
}

function Facts({ dialog }: { readonly dialog: Review }): ReactNode {
  const { repoPrText, videoSizeText, VIDEO } = useCopy();
  const { review, repo, number } = dialog;
  return (
    <dl className="lb-video-facts">
      <div>
        <dt>{VIDEO.pull}</dt>
        <dd>{repoPrText({ repo, number })}</dd>
      </div>
      <div>
        <dt>{VIDEO.file}</dt>
        <dd>
          <Prose text={review.name} />
        </dd>
      </div>
      <div>
        <dt>{VIDEO.size}</dt>
        <dd>{videoSizeText(review.size)}</dd>
      </div>
      <div>
        <dt>{VIDEO.viewers}</dt>
        <dd>{review.public ? VIDEO.everyone : VIDEO.members}</dd>
      </div>
    </dl>
  );
}

function Acts({
  dialog,
  why,
  onVideo,
  onClose,
}: Moves & { readonly dialog: Review; readonly why: string } & {
  readonly onClose: () => void;
}): ReactNode {
  const { UI, VIDEO } = useCopy();
  const { item, number, repo, replacing, review, note } = dialog;
  const choosing = note?.kind === "choosing";
  const able = canAttach(dialog) && !choosing;
  return (
    <div className="lb-confirm-actions">
      <Button
        size="lg"
        variant="primary"
        label={VIDEO.confirm}
        isDisabled={!able}
        {...(able ? {} : { "aria-describedby": why })}
        onClick={() => {
          onVideo({ act: "attach", item, number, pick: review.pick });
        }}
      />
      <Button
        className="lb-outline"
        size="lg"
        label={VIDEO.again}
        isDisabled={choosing}
        onClick={() => {
          onVideo({ act: "choose", item, number, repo, replacing });
        }}
      />
      <Button size="lg" label={UI.cancel} data-autofocus onClick={onClose} />
    </div>
  );
}

/** 押せない理由を1文で出す。非公開なら見なくても付けられるので出さない */
function Waiting({ dialog, id }: { readonly dialog: Review; readonly id: string }): ReactNode {
  const { VIDEO } = useCopy();
  if (canAttach(dialog)) {
    return null;
  }
  return (
    <p id={id} className="lb-video-note" role="status">
      {dialog.unplayable ? VIDEO.unplayable : VIDEO.watch}
    </p>
  );
}

function Ask({
  dialog,
  onVideo,
  onVideoScreen,
  onClose,
}: Moves & { readonly dialog: Review; readonly onClose: () => void }): ReactNode {
  const { VIDEO } = useCopy();
  const why = useId();
  return (
    <div className="lb-confirm lb-ask lb-video-ask">
      <h2>{dialog.replacing ? VIDEO.replaceTitle : VIDEO.attachTitle}</h2>
      <Facts dialog={dialog} />
      <p>{VIDEO.keepsFile}</p>
      <Waiting dialog={dialog} id={why} />
      <Player dialog={dialog} onVideoScreen={onVideoScreen} />
      {dialog.note !== null && (
        <VideoNoteLine
          status={dialog.note.kind === "sending" ? { kind: "working", act: dialog.note.act } : dialog.note}
        />
      )}
      <Acts dialog={dialog} why={why} onVideo={onVideo} onVideoScreen={onVideoScreen} onClose={onClose} />
    </div>
  );
}

/** 解説動画の確かめの窓。付ける前の見直しと、本文から外す前の確かめ */
export function VideoDialog({
  dialog,
  onVideo,
  onVideoScreen,
}: Moves & { readonly dialog: VideoDialogState | null }): ReactNode {
  const { VIDEO } = useCopy();
  const review = dialog?.kind === "review" ? dialog : null;
  const close = (): void => {
    if (review !== null) {
      onVideo({ act: "cancel", item: review.item, number: review.number, pick: review.review.pick });
    }
    onVideoScreen({ type: "videoClosed" });
  };
  return (
    <>
      <BoardDialog
        isOpen={review !== null}
        onOpenChange={(open) => {
          if (!open) {
            close();
          }
        }}
        purpose="form"
        width={620}
        role="alertdialog"
        aria-label={review?.replacing === true ? VIDEO.replaceTitle : VIDEO.attachTitle}
      >
        {review !== null && <Ask dialog={review} onVideo={onVideo} onVideoScreen={onVideoScreen} onClose={close} />}
      </BoardDialog>
      <ConfirmDialog
        isOpen={dialog?.kind === "remove"}
        onOpenChange={(open) => {
          if (!open) {
            close();
          }
        }}
        title={VIDEO.removeTitle}
        keep={VIDEO.removeKeep}
        act={VIDEO.remove}
        onAct={() => {
          if (dialog?.kind === "remove") {
            onVideo({ act: "remove", item: dialog.item, number: dialog.number, seen: dialog.seen });
          }
        }}
      >
        {VIDEO.removeBody}
      </ConfirmDialog>
    </>
  );
}

import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import { SegmentedControl, SegmentedControlItem } from "@astryxdesign/core/SegmentedControl";
import type { ReactNode } from "react";
import type { VideoStatus, VideoView } from "@/domain/views/video.view";
import { useCopy } from "@/interface/app/CopyContext";
import { FAILED_ICON, VIDEO_ICON } from "@/interface/copy/ui-icons";
import type { DoneMoves } from "@/interface/parts/DoneList";
import { Prose } from "@/interface/parts/Prose";
import { StatusMark } from "@/interface/parts/StatusMark";

/** 新設: 中身の解説動画の欄が受ける値（流用しない） */
export type VideoActionsProps = {
  readonly view: VideoView;
  readonly onVideo: DoneMoves["onVideo"];
  readonly onVideoScreen: DoneMoves["onVideoScreen"];
  readonly embedded?: boolean;
};

type Panel = Extract<VideoView, { kind: "panel" }>;
type Moves = Pick<VideoActionsProps, "onVideo" | "onVideoScreen">;

/** 新設: 出す1文と、失敗として目立たせるか（流用しない） */
type Line = { readonly text: string; readonly failed: boolean };

function useLine(status: VideoStatus): Line {
  const { VIDEO, VIDEO_REFUSALS, sendFailure, videoResultText } = useCopy();
  switch (status.kind) {
    case "choosing":
      return { text: VIDEO.choosing, failed: false };
    case "working":
      return { text: status.act === "attach" ? VIDEO.attaching : VIDEO.removing, failed: false };
    case "refused":
      return { text: VIDEO_REFUSALS[status.why], failed: true };
    case "lost":
      return { text: sendFailure(status.result), failed: true };
    case "result":
      return { text: videoResultText(status), failed: status.result !== "done" || status.others !== "" };
  }
}

/** 断られた理由や送った結果。gh の断りの字があれば添える */
export function VideoNoteLine({ status }: { readonly status: VideoStatus }): ReactNode {
  const { text, failed } = useLine(status);
  return (
    <div className="lb-video-note" role={failed ? "alert" : "status"}>
      {failed ? (
        <StatusMark tone="stopped" icon={FAILED_ICON}>
          {text}
        </StatusMark>
      ) : (
        <p>{text}</p>
      )}
      {status.kind === "result" && status.result !== "done" && <Prose text={status.said} />}
    </div>
  );
}

function Picker({ view, onVideoScreen }: { readonly view: Panel } & Pick<Moves, "onVideoScreen">): ReactNode {
  const { repoPrText, VIDEO } = useCopy();
  return (
    <SegmentedControl
      size="sm"
      label={VIDEO.choosePull}
      value={String(view.number)}
      onChange={(value) => {
        onVideoScreen({ type: "videoSelected", item: view.item, number: Number(value) });
      }}
    >
      {view.choices.map((number) => (
        <SegmentedControlItem key={number} value={String(number)} label={repoPrText({ repo: null, number })} />
      ))}
    </SegmentedControl>
  );
}

function Buttons({ view, onVideo, onVideoScreen }: { readonly view: Panel } & Moves): ReactNode {
  const { VIDEO } = useCopy();
  const { item, number, repo, attach, remove, mark, busy } = view;
  return (
    <div className="lb-video-acts">
      {attach !== null && (
        <Button
          className="lb-outline"
          size="lg"
          label={attach === "replace" ? VIDEO.replace : VIDEO.attach}
          icon={<Icon icon={VIDEO_ICON} size="sm" />}
          isDisabled={busy}
          onClick={() => {
            onVideo({ act: "choose", item, number, repo, replacing: attach === "replace" });
          }}
        />
      )}
      {remove && (
        <Button
          className="lb-outline"
          size="lg"
          label={VIDEO.remove}
          isDisabled={busy}
          onClick={() => {
            onVideoScreen({ type: "videoRemoveAsked", item, number, seen: mark });
          }}
        />
      )}
    </div>
  );
}

function After({ view, onVideo }: { readonly view: Panel } & Pick<Moves, "onVideo">): ReactNode {
  const { gitHubText, UI, VIDEO } = useCopy();
  const { openPull, url, retry, repo, number } = view;
  const name = gitHubText(repo, number, true);
  return (
    <div className="lb-video-acts">
      {openPull && url !== null && (
        <Button
          className="lb-outline"
          size="lg"
          label={`${name}${UI.newTab}`}
          href={url}
          target="_blank"
          rel="noopener noreferrer"
        >
          {name}
        </Button>
      )}
      {retry !== null && (
        <Button
          className="lb-outline"
          size="lg"
          label={VIDEO.retry}
          onClick={() => {
            onVideo(retry);
          }}
        />
      )}
    </div>
  );
}

function Body({ view }: { readonly view: Panel }): ReactNode {
  const { VIDEO } = useCopy();
  switch (view.body) {
    case "attached":
      return <p>{VIDEO.has}</p>;
    case "partial":
      return <p>{VIDEO.halfway}</p>;
    case "broken":
      return <p>{VIDEO.broken}</p>;
    case "none":
      return null;
  }
}

/** 解説動画を付ける・差し替える・外す欄。embedded は作る欄の中で、見出しと PR の選びを重ねない */
export function VideoActions({ view, onVideo, onVideoScreen, embedded = false }: VideoActionsProps): ReactNode {
  const { VIDEO } = useCopy();
  if (view.kind === "appOnly") {
    return <p className="lb-pull-why">{VIDEO.appOnly}</p>;
  }
  const parts = (
    <>
      <Body view={view} />
      <Buttons view={view} onVideo={onVideo} onVideoScreen={onVideoScreen} />
      {view.status !== null && <VideoNoteLine status={view.status} />}
      <After view={view} onVideo={onVideo} />
    </>
  );
  if (embedded) {
    return parts;
  }
  return (
    <section className="lb-video">
      <h3>{VIDEO.heading}</h3>
      {view.choices.length > 0 && <Picker view={view} onVideoScreen={onVideoScreen} />}
      {parts}
    </section>
  );
}

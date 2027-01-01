import { Button } from "@astryxdesign/core/Button";
import { Collapsible } from "@astryxdesign/core/Collapsible";
import type { ReactNode, RefObject } from "react";
import type { MadeNotes } from "@/domain/views/make.view";
import { useCopy } from "@/interface/app/CopyContext";
import { Prose } from "@/interface/parts/Prose";

/** 再生を断られても、押した位置には移っている。操作の付いた再生から始められる */
function playFrom(video: HTMLVideoElement, at: number): void {
  video.currentTime = at;
  video.scrollIntoView({ block: "nearest" });
  video.play().catch((error: unknown) => {
    reportError(error);
  });
}

/** 場面の一覧。押すと、その時刻から再生する */
export function MadeScenes({
  scenes,
  player,
}: {
  readonly scenes: MadeNotes["scenes"];
  readonly player: RefObject<HTMLVideoElement | null>;
}): ReactNode {
  const { MAKE, makeScenesText } = useCopy();
  if (scenes.length === 0) {
    return null;
  }
  return (
    <Collapsible
      defaultIsOpen={false}
      trigger={<span className="lb-make-summary">{makeScenesText(scenes.length)}</span>}
    >
      <ol className="lb-make-scenes">
        {scenes.map((scene) => (
          <li key={scene.at}>
            <Button
              className="lb-outline"
              size="lg"
              label={`${scene.time} ${MAKE.play}`}
              onClick={() => {
                if (player.current !== null) {
                  playFrom(player.current, scene.at);
                }
              }}
            >
              {scene.time}
            </Button>
            <Prose text={scene.text} />
          </li>
        ))}
      </ol>
    </Collapsible>
  );
}

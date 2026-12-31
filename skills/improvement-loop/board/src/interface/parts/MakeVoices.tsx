import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import { SegmentedControl, SegmentedControlItem } from "@astryxdesign/core/SegmentedControl";
import type { ReactNode } from "react";
import type { MakeVoice } from "@/contract/loop-board.types";
import type { MakeAsk, MakeBoard } from "@/domain/make";
import type { FlatOrder, OrderEdits } from "@/domain/make-order";
import type { Item } from "@/domain/route";
import { useCopy } from "@/interface/app/CopyContext";
import { PLAY_ICON } from "@/interface/copy/ui-icons";
import { Prose } from "@/interface/parts/Prose";

/** 新設: 声の欄が受ける値（流用しない） */
type VoicesProps = {
  readonly item: Item;
  readonly order: FlatOrder;
  readonly make: MakeBoard;
  readonly onEdit: (edits: OrderEdits) => void;
  readonly onMake: (ask: MakeAsk) => void;
};

const speedOf = (order: FlatOrder): number => order.speed ?? 1;

/** 頼んだ声のサンプル。自動で鳴らせないスマホのために、操作の付いた再生を出す */
function Sample({ make }: Pick<VoicesProps, "make">): ReactNode {
  const { MAKE } = useCopy();
  const sample = make.sample;
  if (sample === null) {
    return null;
  }
  if (sample.state === "preparing") {
    return <p role="status">{MAKE.preparing}</p>;
  }
  if (sample.state === "failed") {
    return (
      <div role="alert">
        <p>{MAKE.sampleFailed}</p>
        <Prose text={sample.why} />
      </div>
    );
  }
  const query = new URLSearchParams({ speaker: sample.speaker, speed: String(sample.speed) });
  return (
    <audio
      key={query.toString()}
      className="lb-make-audio"
      controls
      autoPlay
      src={`make.wav?${query.toString()}`}
      aria-label={MAKE.sample}
    >
      <track kind="captions" />
    </audio>
  );
}

function Voice({ voice, order, item, onEdit, onMake }: VoicesProps & { readonly voice: MakeVoice }): ReactNode {
  const { MAKE } = useCopy();
  const chosen = order.voice?.speaker === voice.speaker && order.voice.name === voice.name;
  return (
    <li className="lb-make-voice">
      <Button
        className="lb-outline lb-make-pick"
        size="lg"
        label={voice.name}
        aria-pressed={chosen}
        onClick={() => {
          onEdit({ voice: { speaker: voice.speaker, name: voice.name } });
        }}
      />
      <Button
        className="lb-outline"
        size="lg"
        label={`${voice.name} ${MAKE.listen}`}
        icon={<Icon icon={PLAY_ICON} size="sm" />}
        onClick={() => {
          onMake({ item, act: "sample", speaker: voice.speaker, speed: speedOf(order) });
        }}
      >
        {MAKE.listen}
      </Button>
      <span className="lb-make-sub">{voice.license}</span>
    </li>
  );
}

/** 声と速さ。選んだ速さは「聞く」にも効く */
export function MakeVoices(props: VoicesProps): ReactNode {
  const { MAKE, MAKE_SPEEDS } = useCopy();
  const { item, order, make, onEdit, onMake } = props;
  const voices = make.data?.voices.voices ?? [];
  return (
    <>
      <SegmentedControl
        label={MAKE.speed}
        size="lg"
        value={order.speed === null ? "" : String(order.speed)}
        onChange={(value) => {
          onEdit({ speed: Number(value) });
        }}
      >
        {MAKE_SPEEDS.map((speed) => (
          <SegmentedControlItem key={speed.value} value={String(speed.value)} label={speed.label} />
        ))}
      </SegmentedControl>
      {voices.length === 0 ? (
        <>
          <p>{MAKE.noVoices}</p>
          <Button
            className="lb-outline"
            size="lg"
            label={MAKE.loadVoices}
            onClick={() => {
              onMake({ item, act: "voices" });
            }}
          />
        </>
      ) : (
        <ul className="lb-make-voices" aria-label={MAKE.voiceList}>
          {voices.map((voice) => (
            <Voice key={`${voice.speaker} ${voice.name}`} {...props} voice={voice} />
          ))}
        </ul>
      )}
      <Sample make={make} />
    </>
  );
}

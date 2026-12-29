import {
  DropdownMenu,
  DropdownMenuGroup,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
} from "@astryxdesign/core/DropdownMenu";
import { type ReactNode, useId } from "react";
import type { Item } from "@/domain/route";
import type { SteerView, SteerTarget as Target } from "@/domain/views/steer.view";
import { useCopy } from "@/interface/app/CopyContext";
import { Prose } from "@/interface/parts/Prose";

const MENU_MAX_HEIGHT = 480;

function Option({ target }: { readonly target: Target }): ReactNode {
  const { STEER, targetStateText } = useCopy();
  const { id, title } = target;
  return (
    <DropdownMenuRadioItem
      value={id}
      label={
        <span className="lb-steer-option">
          {title === null ? STEER.roundOption : <Prose text={title} display="inline" />}
        </span>
      }
      description={
        <span className="lb-steer-option-note">{title === null ? STEER.roundOptionNote : targetStateText(target)}</span>
      }
    />
  );
}

/** 題は自由文で label の字にできないので、読み上げの名は見えている字を指す */
function Picked({ target, id }: { readonly target: Target; readonly id: string }): ReactNode {
  const { STEER } = useCopy();
  return (
    <span className="lb-steer-picked" id={id}>
      <span className="lb-steer-mark">{STEER.targetMark}</span>
      {target.title === null ? STEER.round : <Prose text={target.title} maxLines={1} />}
    </span>
  );
}

/** 宛先のボタンと一覧。どのループの物かの見出しは、ループが2つ以上のときだけ出す */
export function SteerTarget({
  view,
  onTarget,
}: {
  readonly view: SteerView;
  readonly onTarget: (item: Item) => void;
}): ReactNode {
  const { loopTitleText, STEER } = useCopy();
  const id = useId();
  const { groups, target, frozen } = view;
  if (groups.length === 0) {
    return <p>{STEER.noTargets}</p>;
  }
  const picked =
    target === null
      ? { label: STEER.choose }
      : { label: STEER.target, "aria-labelledby": id, children: <Picked target={target} id={id} /> };
  return (
    <DropdownMenu
      button={{ ...picked, className: "lb-steer-pick", size: "lg", isDisabled: frozen }}
      menuMaxHeight={MENU_MAX_HEIGHT}
    >
      <DropdownMenuRadioGroup
        label={STEER.target}
        value={target?.id}
        onChange={(chosen) => {
          const next = groups.flatMap(({ targets }) => targets).find((one) => one.id === chosen);
          if (next !== undefined) {
            onTarget(next.item);
          }
        }}
      >
        {groups.map(({ key, loop, targets }) => (
          <DropdownMenuGroup key={key} {...(groups.length > 1 ? { title: loopTitleText(loop) } : {})}>
            {targets.map((one) => (
              <Option key={one.id} target={one} />
            ))}
          </DropdownMenuGroup>
        ))}
      </DropdownMenuRadioGroup>
    </DropdownMenu>
  );
}

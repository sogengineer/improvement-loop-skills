import type { ReactNode } from "react";
import {
  type FlatOrder,
  MAIN_FIELDS,
  MORE_FIELDS,
  type OrderFault,
  type OrderField,
  type Origin,
} from "@/domain/make-order";
import { useCopy } from "@/interface/app/CopyContext";
import type { Copy } from "@/interface/copy/ui-copy";
import { FAILED_ICON } from "@/interface/copy/ui-icons";
import { StatusMark } from "@/interface/parts/StatusMark";

type Shown = (copy: Copy, order: FlatOrder) => string;

const speedName = ({ MAKE_SPEEDS }: Copy, order: FlatOrder): string | undefined =>
  MAKE_SPEEDS.find((one) => one.value === order.speed)?.label;

const voiceText: Shown = (copy, order) => {
  const { MAKE, LIST_JOIN } = copy;
  const name = order.voice?.name;
  const speed = speedName(copy, order);
  return name === undefined && speed === undefined
    ? MAKE.auto
    : `${name ?? MAKE.auto}${LIST_JOIN}${speed ?? MAKE.auto}`;
};

const includeText: Shown = ({ MAKE, LIST_JOIN }, { include }) =>
  (include ?? [])
    .map((item) => item.text)
    .filter((text) => text !== "")
    .join(LIST_JOIN) || MAKE.auto;

const SHOWN: Readonly<Record<OrderField, Shown>> = {
  who: ({ MAKE }, { who }) => who ?? MAKE.auto,
  message: ({ MAKE }, { message }) => message ?? MAKE.auto,
  title: ({ MAKE }, { title }) => title ?? MAKE.auto,
  example: ({ MAKE }, { example }) => example ?? MAKE.auto,
  note: ({ MAKE }, { note }) => note ?? MAKE.none,
  voice: voiceText,
  speed: (copy, order) => speedName(copy, order) ?? copy.MAKE.auto,
  include: includeText,
  knows: ({ MAKE, LIST_JOIN }, { knows }) => (knows === null ? MAKE.auto : knows.join(LIST_JOIN) || MAKE.none),
  avoid: ({ MAKE, LIST_JOIN }, { avoid }) => avoid.filter((word) => word !== "").join(LIST_JOIN) || MAKE.none,
};

/** 欄1つの値を字にする。何も選ばない欄は、触れないこととほかの注文だけ「無し」 */
export const orderText = (copy: Copy, field: OrderField, order: FlatOrder): string => SHOWN[field](copy, order);

const FIELDS: readonly OrderField[] = [...MAIN_FIELDS, ...MORE_FIELDS].filter((field) => field !== "speed");

const isSet = (order: FlatOrder, field: OrderField): boolean => {
  if (field === "voice") {
    return order.voice !== null || order.speed !== null;
  }
  const value = order[field];
  return Array.isArray(value) ? value.length > 0 : value !== null;
};

/** 声の欄の出どころは、声と速さのうち、おまかせでない方 */
export function originOf(origins: (field: OrderField) => Origin, field: OrderField): Origin {
  const own = origins(field);
  return field === "voice" && own === "auto" ? origins("speed") : own;
}

/** いまの注文の要約。origins があれば値の横に出どころを、faults があれば欄に理由を出す */
export function MakeBrief({
  order,
  origins,
  faults,
}: {
  readonly order: FlatOrder;
  readonly origins: ((field: OrderField) => Origin) | null;
  readonly faults: readonly OrderFault[];
}): ReactNode {
  const copy = useCopy();
  const { MAKE, MAKE_FIELDS, MAKE_ORIGINS, makeFaultText } = copy;
  const set = FIELDS.filter((field) => isSet(order, field));
  return (
    <div className="lb-make-brief">
      {set.length > 0 && (
        <dl className="lb-video-facts">
          {set.map((field) => (
            <div key={field}>
              <dt>{MAKE_FIELDS[field]}</dt>
              <dd>
                {orderText(copy, field, order)}
                {origins !== null && <span className="lb-make-tag">{MAKE_ORIGINS[originOf(origins, field)]}</span>}
                {faults
                  .filter((fault) => fault.field === field)
                  .map((fault) => (
                    <div key={`${fault.kind}${"word" in fault ? fault.word : ""}`} role="alert">
                      <StatusMark tone="stopped" icon={FAILED_ICON}>
                        {makeFaultText(fault)}
                      </StatusMark>
                    </div>
                  ))}
              </dd>
            </div>
          ))}
        </dl>
      )}
      <p className="lb-make-sub">{set.length === 0 ? MAKE.allAuto : MAKE.restAuto}</p>
    </div>
  );
}

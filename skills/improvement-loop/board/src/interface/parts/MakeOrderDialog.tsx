import { Button } from "@astryxdesign/core/Button";
import { CheckboxInput } from "@astryxdesign/core/CheckboxInput";
import { Collapsible } from "@astryxdesign/core/Collapsible";
import { RadioList, RadioListItem } from "@astryxdesign/core/RadioList";
import { TextArea } from "@astryxdesign/core/TextArea";
import { TextInput } from "@astryxdesign/core/TextInput";
import type { ReactNode } from "react";
import type { MakeOrder } from "@/contract/loop-board.types";
import type { MakeAsk, MakeBoard } from "@/domain/make";
import {
  AUTO,
  type FlatOrder,
  flatOrder,
  MAIN_FIELDS,
  MORE_FIELDS,
  type OrderEdits,
  type OrderField,
  type OrderRow,
  originOf,
  wireOrder,
} from "@/domain/make-order";
import type { MakeView } from "@/domain/views/make.view";
import { useCopy } from "@/interface/app/CopyContext";
import { BoardDialog } from "@/interface/parts/BoardDialog";
import { orderText } from "@/interface/parts/MakeBrief";
import { MakeField } from "@/interface/parts/MakeField";
import { MakeVoices } from "@/interface/parts/MakeVoices";

const isMore = (field: OrderField): boolean => MORE_FIELDS.some((one) => one === field);

const given = (words: readonly string[]): string[] => words.filter((word) => word.trim() !== "");

/** 書きかけの空の欄は送らない。配る側が空の字を断るため */
export function sendable(order: MakeOrder): MakeOrder {
  const include = (order.include ?? []).filter((item) => item.text.trim() !== "");
  const knows = order.audience.knows;
  return wireOrder({
    ...flatOrder(order),
    knows: knows === null ? null : given(knows),
    avoid: given(order.avoid ?? []),
    include: include.length === 0 ? null : include.map((item, at) => ({ id: String(at + 1), text: item.text })),
  });
}

/** 頼む前の中身があれば作り直し、無ければ新しく頼む */
export function startAsk(view: MakeView): MakeAsk {
  const { item, number, id } = view;
  const order = sendable(view.form.order);
  return view.body.kind === "idle" ? { item, number, order, act: "ask" } : { item, number, id, order, act: "remake" };
}

/** 新設: 欄の中身が受ける値（流用しない） */
type Editing = {
  readonly view: MakeView;
  readonly make: MakeBoard;
  readonly order: FlatOrder;
  readonly summary: string;
  readonly onEdit: (edits: OrderEdits) => void;
  readonly onMake: (ask: MakeAsk) => void;
};

/** カンマなどの字で語に分けると打つ途中で消えるので、語ごとの欄にし、打つ間の焦点は位置の鍵で保つ */
function Words({
  label,
  words,
  onChange,
}: {
  readonly label: string;
  readonly words: readonly string[];
  readonly onChange: (words: string[]) => void;
}): ReactNode {
  const fields = [...words, ""].map((word, at) => ({ id: `w${String(at)}`, word, at }));
  return fields.map(({ id, word, at }) => (
    <TextInput
      key={id}
      size="lg"
      label={label}
      isLabelHidden={at > 0}
      value={word}
      onChange={(value) => {
        onChange(given(words.toSpliced(at, 1, value)));
      }}
    />
  ));
}

function Who({ order, onEdit }: Editing): ReactNode {
  const { MAKE, MAKE_FIELDS, MAKE_WHO } = useCopy();
  return (
    <>
      <RadioList
        label={MAKE_FIELDS.who}
        isLabelHidden
        value={order.who ?? ""}
        onChange={(who) => {
          onEdit({ who });
        }}
      >
        {MAKE_WHO.map((who) => (
          <RadioListItem key={who} value={who} label={who} />
        ))}
      </RadioList>
      <TextInput
        size="lg"
        label={MAKE.otherWho}
        value={order.who === null || MAKE_WHO.includes(order.who) ? "" : order.who}
        onChange={(value) => {
          onEdit({ who: value === "" ? null : value });
        }}
      />
    </>
  );
}

function Message({ order, summary, onEdit }: Editing): ReactNode {
  const { MAKE } = useCopy();
  return (
    <>
      {summary !== "" && (
        <>
          <p className="lb-make-sub">{MAKE.prSummary}</p>
          <p>{summary}</p>
          <Button
            className="lb-outline"
            size="lg"
            label={MAKE.usePr}
            onClick={() => {
              onEdit({ message: summary });
            }}
          />
        </>
      )}
      <TextArea
        label={MAKE.message}
        rows={2}
        value={order.message ?? ""}
        onChange={(value) => {
          onEdit({ message: value === "" ? null : value });
        }}
      />
    </>
  );
}

function Include({ view, order, onEdit }: Editing): ReactNode {
  const { MAKE } = useCopy();
  const items = (order.include ?? []).map((item) => item.text);
  const candidates = view.form.candidates;
  const custom = items.filter((text) => !candidates.includes(text));
  const set = (texts: readonly string[]): void => {
    onEdit({ include: texts.length === 0 ? null : texts.map((text, at) => ({ id: String(at + 1), text })) });
  };
  return (
    <>
      <p className="lb-make-sub">{MAKE.include}</p>
      {candidates.map((text) => (
        <CheckboxInput
          key={text}
          label={text}
          value={items.includes(text)}
          onChange={(on) => {
            set(on ? [...items, text] : items.filter((one) => one !== text));
          }}
        />
      ))}
      <Words
        label={MAKE.addInclude}
        words={custom}
        onChange={(words) => {
          set([...items.filter((text) => candidates.includes(text)), ...words]);
        }}
      />
    </>
  );
}

function Title({ order, onEdit }: Editing): ReactNode {
  const { MAKE, makeTitleCountText } = useCopy();
  return (
    <>
      <TextInput
        size="lg"
        label={MAKE.titleInput}
        value={order.title ?? ""}
        onChange={(value) => {
          onEdit({ title: value === "" ? null : value });
        }}
      />
      <p className="lb-make-sub">{makeTitleCountText([...(order.title ?? "")].length)}</p>
    </>
  );
}

function Knows({ order, onEdit }: Editing): ReactNode {
  const { MAKE } = useCopy();
  return (
    <Words
      label={MAKE.addKnows}
      words={order.knows ?? []}
      onChange={(words) => {
        onEdit({ knows: words.length === 0 ? null : words });
      }}
    />
  );
}

function Avoid({ order, onEdit }: Editing): ReactNode {
  const { MAKE } = useCopy();
  return (
    <Words
      label={MAKE.addAvoid}
      words={order.avoid}
      onChange={(words) => {
        onEdit({ avoid: words });
      }}
    />
  );
}

function Free({ field, order, onEdit }: Editing & { readonly field: "example" | "note" }): ReactNode {
  const { MAKE } = useCopy();
  return (
    <TextArea
      label={field === "example" ? MAKE.example : MAKE.note}
      rows={2}
      value={order[field] ?? ""}
      onChange={(value) => {
        onEdit({ [field]: value === "" ? null : value });
      }}
    />
  );
}

const EDITORS: Readonly<Record<Exclude<OrderField, "speed">, (props: Editing) => ReactNode>> = {
  who: Who,
  message: Message,
  include: Include,
  title: Title,
  voice: (props) => <MakeVoices item={props.view.item} {...props} />,
  knows: Knows,
  avoid: Avoid,
  example: (props) => <Free field="example" {...props} />,
  note: (props) => <Free field="note" {...props} />,
};

const resetOf = (field: OrderField): OrderEdits =>
  field === "voice" ? { voice: null, speed: null } : { [field]: AUTO[field] };

function Rows({ fields, ...editing }: Editing & { readonly fields: readonly OrderField[] }): ReactNode {
  const copy = useCopy();
  const rows = editing.view.form.rows;
  const rowOf = (field: OrderField): OrderRow | undefined => rows.find((row) => row.field === field);
  return (
    <ul className="lb-make-fields">
      {fields.map((field) => {
        if (field === "speed") {
          return null;
        }
        const Editor = EDITORS[field];
        return (
          <MakeField
            key={field}
            name={copy.MAKE_FIELDS[field]}
            value={orderText(copy, field, editing.order)}
            origin={originOf((one) => rowOf(one)?.origin ?? "auto", field)}
            faults={rowOf(field)?.faults ?? []}
            onReset={() => {
              editing.onEdit(resetOf(field));
            }}
          >
            <Editor {...editing} />
          </MakeField>
        );
      })}
    </ul>
  );
}

function Lead({ view }: Pick<Editing, "view">): ReactNode {
  const { MAKE } = useCopy();
  if (view.body.kind === "idle") {
    return <p className="lb-make-sub">{MAKE.openOnly}</p>;
  }
  const { body } = view;
  return (
    <>
      {(body.kind !== "made" || body.unfinished) && <p>{MAKE.remakeWorking}</p>}
      {body.kind === "made" && <p>{MAKE.remakeMade}</p>}
    </>
  );
}

function Foot({ view, onEdit, onMake, onClose }: Editing & { readonly onClose: () => void }): ReactNode {
  const { MAKE, makeFaultsText } = useCopy();
  const remake = view.body.kind !== "idle";
  const bad = view.form.faults.length;
  return (
    <>
      <p className="lb-make-sub">{MAKE.cost}</p>
      {bad > 0 && <p role="status">{makeFaultsText(bad)}</p>}
      <div className="lb-confirm-actions">
        <Button
          size="lg"
          variant="primary"
          label={remake ? MAKE.resubmit : MAKE.submit}
          isDisabled={bad > 0 || view.busy}
          onClick={() => {
            onMake(startAsk(view));
          }}
        />
        {!remake && (
          <Button
            className="lb-outline"
            size="lg"
            label={MAKE.everythingAuto}
            onClick={() => {
              onEdit(AUTO);
            }}
          />
        )}
        <Button size="lg" label={remake ? MAKE.keepMaking : MAKE.close} data-autofocus onClick={onClose} />
      </div>
    </>
  );
}

/** 動画の注文の窓。変えた欄は閉じても残り、次に開いても続きから直せる */
export function MakeOrderDialog({
  isOpen,
  onClose,
  ...editing
}: Omit<Editing, "order"> & { readonly isOpen: boolean; readonly onClose: () => void }): ReactNode {
  const { MAKE } = useCopy();
  const title = editing.view.body.kind === "idle" ? MAKE.orderTitle : MAKE.remakeTitle;
  const order = flatOrder(editing.view.form.order);
  return (
    <BoardDialog
      isOpen={isOpen}
      onOpenChange={(open) => {
        if (!open) {
          onClose();
        }
      }}
      purpose="form"
      width={620}
      aria-label={title}
    >
      {isOpen && (
        <div className="lb-confirm lb-ask lb-make-dialog">
          <h2>{title}</h2>
          <Lead view={editing.view} />
          <Rows {...editing} order={order} fields={MAIN_FIELDS} />
          <Collapsible
            defaultIsOpen={editing.view.form.faults.some((fault) => isMore(fault.field))}
            trigger={<span className="lb-make-summary">{MAKE.more}</span>}
          >
            <Rows {...editing} order={order} fields={MORE_FIELDS} />
          </Collapsible>
          <Foot {...editing} order={order} onClose={onClose} />
        </div>
      )}
    </BoardDialog>
  );
}

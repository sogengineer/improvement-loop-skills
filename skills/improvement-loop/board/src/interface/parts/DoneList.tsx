import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import { SegmentedControl, SegmentedControlItem } from "@astryxdesign/core/SegmentedControl";
import { TextInput } from "@astryxdesign/core/TextInput";
import { type ReactNode, useRef } from "react";
import type { Change } from "@/domain/changes";
import type { Item } from "@/domain/route";
import type { DoneGroup, DoneLook, DoneSection, DoneView } from "@/domain/views/done.view";
import type { MergeAskRow } from "@/domain/views/merge.view";
import { FOLDED_ICON, OFFLINE_ICON } from "@/interface/copy/ui-icons";
import { DONE_GROUPS, everyText, UI, unfoldText, unknownReposText } from "@/interface/copy/ui-labels";
import { DoneRow } from "@/interface/parts/DoneRow";
import { MergeNote } from "@/interface/parts/MergeNote";
import { PickBar } from "@/interface/parts/PickBar";
import { StatusMark } from "@/interface/parts/StatusMark";

/** 新設: 完了の一覧から出る操作の組。状態を持つ根が結ぶ（流用しない） */
export type DoneMoves = {
  readonly onSearch: (query: string) => void;
  readonly onFilter: (filter: DoneLook["filter"]) => void;
  readonly onUnfold: (group: DoneGroup) => void;
  readonly onPick: (keys: readonly string[], on: boolean) => void;
  readonly onUnpick: () => void;
  readonly onAsk: (rows: readonly MergeAskRow[] | null) => void;
  readonly onChange: (change: Change) => void;
  readonly onSolve: (item: Item) => void;
  readonly onNoteClosed: (id: number) => void;
};

const FILTERS: readonly { readonly id: DoneLook["filter"]; readonly label: string }[] = [
  { id: "all", label: UI.filterAll },
  { id: "awaiting", label: DONE_GROUPS.awaiting },
  { id: "merged", label: DONE_GROUPS.merged },
  { id: "abandoned", label: DONE_GROUPS.abandoned },
];

/** 同じ要素のまま字を替え、押した後も焦点を残す */
function Every({
  every,
  onPick,
  onUnpick,
}: Pick<DoneMoves, "onPick" | "onUnpick"> & { readonly every: NonNullable<DoneSection["every"]> }): ReactNode {
  return (
    <Button
      className="lb-done-every"
      variant="ghost"
      size="lg"
      label={every.kind === "pick" ? everyText(every.keys.length) : UI.unpick}
      onClick={() => {
        if (every.kind === "pick") {
          onPick(every.keys, true);
        } else {
          onUnpick();
        }
      }}
    />
  );
}

function Section({ section, moves }: { readonly section: DoneSection; readonly moves: DoneMoves }): ReactNode {
  const { id, count, rows, hidden, every } = section;
  return (
    <section>
      <header className="lb-done-head">
        <h2>{DONE_GROUPS[id]}</h2>
        <span className="lb-col-count">{count}</span>
        {every !== null && <Every every={every} onPick={moves.onPick} onUnpick={moves.onUnpick} />}
      </header>
      <ul>
        {rows.map((row) => (
          <DoneRow key={row.key} row={row} onPick={moves.onPick} />
        ))}
      </ul>
      {hidden > 0 && (
        <div className="lb-done-more">
          <Button
            variant="ghost"
            size="lg"
            width="100%"
            label={unfoldText(hidden)}
            endContent={<Icon icon={FOLDED_ICON} size="sm" />}
            onClick={() => {
              moves.onUnfold(id);
            }}
          />
        </div>
      )}
    </section>
  );
}

function Unknown({ names }: { readonly names: readonly string[] }): ReactNode {
  return (
    <div className="lb-done-unknown" role="status">
      {names.length > 0 && (
        <StatusMark tone="mute" icon={OFFLINE_ICON}>
          {unknownReposText(names)}
        </StatusMark>
      )}
    </div>
  );
}

/** 完了の一覧。探す欄と絞り込みは送らずに残し、まとまりだけを縦へ送る */
export function DoneList({
  view,
  query,
  filter,
  moves,
}: {
  readonly view: DoneView;
  readonly query: string;
  readonly filter: DoneLook["filter"];
  readonly moves: DoneMoves;
}): ReactNode {
  const field = useRef<HTMLInputElement>(null);
  const { sections, empty, unknown, picks, note } = view;
  return (
    <section className="lb-done-list" aria-label={UI.doneList}>
      {empty !== "none" && (
        <div className="lb-done-tools">
          <TextInput
            ref={field}
            containerClassName="lb-done-search"
            type="search"
            size="lg"
            label={UI.search}
            isLabelHidden
            placeholder={UI.search}
            value={query}
            onChange={moves.onSearch}
            hasClear
          />
          <SegmentedControl
            size="sm"
            label={UI.filter}
            value={filter}
            onChange={(value) => {
              moves.onFilter(FILTERS.find((one) => one.id === value)?.id ?? "all");
            }}
          >
            {FILTERS.map(({ id, label }) => (
              <SegmentedControlItem key={id} value={id} label={label} />
            ))}
          </SegmentedControl>
        </div>
      )}
      <MergeNote note={note} onClose={moves.onNoteClosed} />
      <div className="lb-done-scroll">
        <Unknown names={unknown} />
        {empty === "none" && <p className="lb-done-empty">{UI.noneDone}</p>}
        {empty === "noMatch" && (
          <div className="lb-done-empty" role="status">
            <p>{UI.noMatch}</p>
            <Button
              className="lb-outline"
              size="lg"
              label={UI.clearFilter}
              onClick={() => {
                moves.onSearch("");
                moves.onFilter("all");
                field.current?.focus();
              }}
            />
          </div>
        )}
        {sections.map((section) => (
          <Section key={section.id} section={section} moves={moves} />
        ))}
      </div>
      {picks.length > 0 && (
        <PickBar
          count={picks.length}
          onUnpick={() => {
            moves.onUnpick();
            field.current?.focus();
          }}
          onMerge={() => {
            moves.onAsk(picks);
          }}
        />
      )}
    </section>
  );
}

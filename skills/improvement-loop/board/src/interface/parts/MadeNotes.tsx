import { Collapsible } from "@astryxdesign/core/Collapsible";
import type { ReactNode } from "react";
import type { MadeNotes as Notes } from "@/domain/views/make.view";
import { useCopy } from "@/interface/app/CopyContext";
import { Prose } from "@/interface/parts/Prose";

/** 読むだけの並びで中身が重なりうるので、位置の番号を名にする */
function numbered<T>(list: readonly T[]): readonly { readonly id: string; readonly one: T }[] {
  return list.map((one, at) => ({ id: `n${String(at)}`, one }));
}

function Differences({ notes }: { readonly notes: Notes }): ReactNode {
  const { MAKE } = useCopy();
  return numbered(notes.differences).map(({ id, one }) => (
    <dl key={id} className="lb-video-facts">
      <div>
        <dt>{MAKE.asked}</dt>
        <dd>
          <Prose text={one.asked} />
        </dd>
      </div>
      <div>
        <dt>{MAKE.did}</dt>
        <dd>
          <Prose text={one.did} />
        </dd>
      </div>
      <div>
        <dt>{MAKE.why}</dt>
        <dd>
          <Prose text={one.why} />
        </dd>
      </div>
    </dl>
  ));
}

/** 注文と違う所と、おまかせで決めたこと。数は開かなくても読める */
export function MadeNotes({ notes }: { readonly notes: Notes }): ReactNode {
  const { MAKE, madeFieldName, makeNotesText } = useCopy();
  return (
    <Collapsible
      defaultIsOpen={false}
      trigger={<span className="lb-make-summary">{makeNotesText(notes.differences.length, notes.decided.length)}</span>}
    >
      <div className="lb-make-edit">
        <Differences notes={notes} />
        <dl className="lb-video-facts">
          {notes.decided.map((one) => (
            <div key={one.field}>
              <dt>{madeFieldName(one.field)}</dt>
              <dd>
                <Prose text={one.value} />
                <Prose text={one.why} type="supporting" />
              </dd>
            </div>
          ))}
        </dl>
        {notes.unchecked.length > 0 && (
          <>
            <p className="lb-make-sub">{MAKE.unchecked}</p>
            {numbered(notes.unchecked).map(({ id, one }) => (
              <Prose key={id} text={one} />
            ))}
          </>
        )}
      </div>
    </Collapsible>
  );
}

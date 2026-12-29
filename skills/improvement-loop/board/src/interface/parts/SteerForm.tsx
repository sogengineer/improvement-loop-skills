import { Button } from "@astryxdesign/core/Button";
import { Link } from "@astryxdesign/core/Link";
import { TextArea } from "@astryxdesign/core/TextArea";
import { TextInput } from "@astryxdesign/core/TextInput";
import type { ReactNode } from "react";
import type { Item } from "@/domain/route";
import type { Addition, SteerDraft } from "@/domain/steering";
import type { SteerView } from "@/domain/views/steer.view";
import { useCopy } from "@/interface/app/CopyContext";
import type { Copy } from "@/interface/copy/ui-copy";
import { FAILED_ICON, SENT_ICONS } from "@/interface/copy/ui-icons";
import { Prose } from "@/interface/parts/Prose";
import { StatusMark } from "@/interface/parts/StatusMark";

/** 新設: 追加の指定の画面から出る操作の組。状態を持つ根が結ぶ（流用しない） */
export type SteerMoves = {
  readonly onTarget: (item: Item) => void;
  readonly onRound: (item: Item) => void;
  readonly onDraft: (key: string, draft: SteerDraft) => void;
  readonly onAdd: (addition: Addition) => void;
};

type FormProps = {
  readonly view: SteerView;
  readonly moves: SteerMoves & { readonly onDraftSwapped: (key: string) => void };
};

const HEAD_ID = "lb-steer-form-title";

const kindOf = ({ target }: SteerView): keyof Copy["STEER_WORDS"] =>
  target !== null && target.title === null ? "round" : "theme";

function TargetTitle({ target }: Pick<SteerView, "target">): ReactNode {
  const { STEER } = useCopy();
  return target === null ? null : (
    <h3 className="lb-steer-title">{target.title === null ? STEER.roundRequest : <Prose text={target.title} />}</h3>
  );
}

/** 読み上げられるように、箱は訳が無い間も置いておく */
function Refused({ view, moves }: FormProps): ReactNode {
  const { STEER, steerFailureText } = useCopy();
  const { refused, round } = view;
  return (
    <div className="lb-steer-refused" role="status">
      {refused !== null && (
        <>
          <span>{steerFailureText(refused)}</span>
          {round !== null && (
            <Button
              className="lb-outline"
              size="lg"
              label={STEER.toRound}
              isDisabled={view.frozen}
              onClick={() => {
                moves.onRound(round);
              }}
            />
          )}
        </>
      )}
    </div>
  );
}

/** 字数は止めない。長い字を貼ったときに黙って切れるため */
function Fields({ view, moves }: FormProps): ReactNode {
  const { STEER, TALK } = useCopy();
  const { key, draft, frozen } = view;
  const edit = (over: Partial<SteerDraft>): void => {
    moves.onDraft(key, { ...draft, ...over });
  };
  const mendedOf = (field: keyof SteerDraft): { readonly description?: string } =>
    view.mended.includes(field) ? { description: TALK.mended } : {};
  return (
    <>
      {kindOf(view) === "round" && (
        <TextInput
          size="lg"
          label={STEER.title}
          {...mendedOf("title")}
          value={draft.title}
          isDisabled={frozen}
          onChange={(title) => {
            edit({ title });
          }}
        />
      )}
      <TextArea
        label={STEER.change}
        rows={5}
        {...mendedOf("change")}
        value={draft.change}
        isDisabled={frozen}
        onChange={(change) => {
          edit({ change });
        }}
      />
      <TextArea
        label={STEER.criteria}
        rows={4}
        {...mendedOf("criteria")}
        value={draft.criteria}
        isDisabled={frozen}
        onChange={(criteria) => {
          edit({ criteria });
        }}
      />
    </>
  );
}

function Done({ view }: Pick<FormProps, "view">): ReactNode {
  const { STEER_WORDS, UI } = useCopy();
  return (
    <>
      <StatusMark tone="done" icon={SENT_ICONS.closed}>
        {STEER_WORDS[kindOf(view)].done}
      </StatusMark>
      {view.seen !== null && (
        <Link className="lb-stop-link" href={view.seen} type="inherit" color="inherit" hasUnderline>
          {UI.seeProgress}
        </Link>
      )}
    </>
  );
}

/** 宛先が1つも無いときと、送れない訳が出ているときは、書いても押せないので足りない物を言わない */
function Note({ view }: Pick<FormProps, "view">): ReactNode {
  const { lackText, TALK, UI } = useCopy();
  const { adding, lack, refused, groups, talk } = view;
  if (talk?.waiting) {
    return TALK.held;
  }
  if (adding?.kind === "added") {
    return <Done view={view} />;
  }
  if (adding?.kind === "sending") {
    return UI.sending;
  }
  return lack === null || refused !== null || groups.length === 0 ? null : lackText(lack, kindOf(view));
}

function Foot({ view, moves }: FormProps): ReactNode {
  const { STEER_WORDS, steerFailureText } = useCopy();
  const { addition, adding } = view;
  return (
    <footer className="lb-steer-foot">
      <Button
        variant="primary"
        size="lg"
        width="100%"
        label={STEER_WORDS[kindOf(view)].act}
        isLoading={adding?.kind === "sending"}
        isDisabled={addition === null && adding?.kind !== "sending"}
        onClick={() => {
          if (addition !== null) {
            moves.onAdd(addition);
          }
        }}
      />
      <div className="lb-steer-note" role="status">
        <Note view={view} />
      </div>
      {adding?.kind === "failed" && (
        <div className="lb-steer-note" role="alert">
          <StatusMark tone="stopped" icon={FAILED_ICON}>
            {steerFailureText(adding.result)}
          </StatusMark>
        </div>
      )}
    </footer>
  );
}

/** 会話の形では、どのループの物かは「いま」の行に出る */
function FormHead({ view, moves }: FormProps): ReactNode {
  const { drawerCrumb, STEER, TALK } = useCopy();
  const { place, talk } = view;
  const under = place === null ? null : drawerCrumb(place);
  const note = talk === null ? under : TALK.rewrites;
  return (
    <header className="lb-steer-form-head">
      <div className="lb-steer-form-name">
        <h2 id={HEAD_ID} tabIndex={-1}>
          {STEER.draft}
        </h2>
        {note !== null && <p className="lb-sup">{note}</p>}
      </div>
      {view.swaps && (
        <Button
          className="lb-outline lb-steer-swap"
          size="lg"
          label={TALK.swap}
          isDisabled={view.frozen}
          onClick={() => {
            moves.onDraftSwapped(view.key);
          }}
        />
      )}
    </header>
  );
}

/** 追加の指定の下書き。押すまで何も届かないので、送れない宛先でも欄は書けるままにする */
export function SteerForm({ view, moves }: FormProps): ReactNode {
  const { STEER, STEER_WORDS } = useCopy();
  const { target } = view;
  return (
    <section className="lb-steer-form" aria-labelledby={HEAD_ID}>
      <FormHead view={view} moves={moves} />
      <div className="lb-steer-fields">
        <TargetTitle target={target} />
        <Refused view={view} moves={moves} />
        <Fields view={view} moves={moves} />
        {target !== null && (
          <div className="lb-sec">
            <h3>{STEER.when}</h3>
            <p>{STEER_WORDS[kindOf(view)].when}</p>
          </div>
        )}
      </div>
      <Foot view={view} moves={moves} />
    </section>
  );
}

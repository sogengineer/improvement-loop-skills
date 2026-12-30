import { RadioList, RadioListItem } from "@astryxdesign/core/RadioList";
import { TextArea } from "@astryxdesign/core/TextArea";
import type { ReactNode, Ref } from "react";
import { ANSWER_LIMIT } from "@/domain/sending";
import type { QuestionAsk } from "@/domain/views/drawer.view";
import { useCopy } from "@/interface/app/CopyContext";
import { Prose } from "@/interface/parts/Prose";

type Edit = (choice: string, text: string) => void;

/** 案の1つ。推す案には「推す案」の字を添える */
function choiceLabel(name: ReactNode, recommended: string | null): ReactNode {
  return (
    <span>
      <span className="lb-choice-name">{name}</span>
      {recommended !== null && <span className="lb-badge">{recommended}</span>}
    </span>
  );
}

function Choices({
  ask,
  locked,
  onEdit,
}: {
  readonly ask: QuestionAsk;
  readonly locked: boolean;
  readonly onEdit: Edit;
}): ReactNode {
  const { UI } = useCopy();
  const { question } = ask;
  return (
    <div className="lb-opts">
      <RadioList
        label={UI.choose}
        value={ask.choice}
        size="sm"
        isDisabled={locked}
        onChange={(choice) => {
          onEdit(choice, ask.text);
        }}
      >
        {question.choices.map((choice) => (
          <div className="lb-opt" key={choice.id}>
            <RadioListItem
              value={choice.id}
              align="first-line"
              label={choiceLabel(
                <Prose text={choice.name} display="inline" />,
                choice.id === question.recommended ? UI.recommended : null,
              )}
              description={<Prose text={choice.effect} type="supporting" />}
            />
          </div>
        ))}
      </RadioList>
    </div>
  );
}

/** 問いの中身。結果を読めない問い（案が空）は題だけを出す。送れない画面では案を選べず、字の欄も出さない */
export function QuestionPanel({
  ask,
  answering,
  headRef,
  onEdit,
}: {
  readonly ask: QuestionAsk;
  readonly headRef: Ref<HTMLHeadingElement>;
  readonly answering: boolean;
  readonly onEdit: Edit;
}): ReactNode {
  const { UI } = useCopy();
  const { question } = ask;
  const locked = !answering || ask.send.busy !== null;
  return (
    <>
      <h2 ref={headRef} tabIndex={-1}>
        <Prose text={question.title} />
      </h2>
      {question.choices.length > 0 && (
        <>
          <div className="lb-sec">
            <h3>{UI.whatHappened}</h3>
            <p>
              <Prose text={question.premise} />
            </p>
          </div>
          <Choices ask={ask} locked={locked} onEdit={onEdit} />
          <div className="lb-sec">
            <h3>{UI.why}</h3>
            <p>
              <Prose text={question.why} />
            </p>
          </div>
          {answering && (
            <TextArea
              label={UI.comment}
              value={ask.text}
              htmlMaxLength={ANSWER_LIMIT}
              isDisabled={locked}
              onChange={(text) => {
                onEdit(ask.choice, text);
              }}
            />
          )}
        </>
      )}
    </>
  );
}

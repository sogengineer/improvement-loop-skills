import { Button } from "@astryxdesign/core/Button";
import { SegmentedControl, SegmentedControlItem } from "@astryxdesign/core/SegmentedControl";
import type { ReactNode } from "react";
import { LANGUAGES, type Language, otherLanguage } from "@/domain/language";
import { useCopy, useSpoken } from "@/interface/app/CopyContext";
import { LANGUAGE_NAMES } from "@/interface/copy/ui-labels";

type SwitchProps = { readonly language: Language; readonly onChoose: (language: Language) => void };

/** 部品の型は lang を持たないが、残りの属性は要素へ渡すので、広げて渡す */
const spoken = (lang: Language): object => ({ lang });

/** 日本語と英語の2択。言語の名は、どちらの画面でもその言語で書く */
export function LanguageSwitch({ language, onChoose }: SwitchProps): ReactNode {
  const { UI } = useCopy();
  return (
    <SegmentedControl
      size="sm"
      label={UI.language}
      value={language}
      onChange={(value) => {
        onChoose(LANGUAGES.find((one) => one === value) ?? language);
      }}
    >
      {LANGUAGES.map((one) => (
        <SegmentedControlItem key={one} value={one} label={LANGUAGE_NAMES[one]} {...spoken(one)} />
      ))}
    </SegmentedControl>
  );
}

/** 狭い幅の上の1行に置く、もう一方の言語のボタン。同じ要素のまま字だけを替え、焦点を残す */
export function OtherLanguage({
  language,
  onChoose,
  className = "lb-nav-other",
}: SwitchProps & { readonly className?: string }): ReactNode {
  const other = otherLanguage(language);
  return (
    <Button
      className={className}
      variant="ghost"
      size="lg"
      label={LANGUAGE_NAMES[other]}
      {...spoken(other)}
      onClick={() => {
        onChoose(other);
      }}
    />
  );
}

/** 開いた窓の中のボタン。後ろの切り替えは押せないので、幅を問わず出す */
export function WindowLanguage(): ReactNode {
  return <OtherLanguage {...useSpoken()} className="lb-window-other" />;
}

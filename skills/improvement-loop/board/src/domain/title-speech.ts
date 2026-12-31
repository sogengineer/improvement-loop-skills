export type SpeechFault = "titleBracket" | "titleList" | "titleCode" | "titleNumber" | "titlePronoun";

const RUBY = /[（(][ぁ-ゖー]+[)）]|(?<=[A-Za-z0-9][+#&!.*-]*)[（(][ァ-ヶー・]+[)）]/g;
const SHAPES: readonly (readonly [SpeechFault, RegExp])[] = [
  ["titleBracket", /[（([［【〔]/],
  ["titleList", /^\s*(?:[・●■◆▪•※＊*①-⑳]|[-－–]\s|[\d０-９]+[.)．）](?![\d０-９]))/m],
  ["titleCode", /`|=>|[=!<>]=|&&|\|\||[{}]|::|(?<![\w-])--[a-z]|[A-Za-z0-9]_[A-Za-z0-9]/],
  ["titlePronoun", /(?<![内外両片右左裏表北南東西上下])側|こちら|そちら|あちら|向こう/],
];
const NAMED_NUMBER = /\d{4}([/.])\d{1,2}\1\d{1,2}(?!\d)|(?:[A-Za-z][\s-]?|第)\d[\d.,:-]*/g;
const THOUSANDS = /^\d{1,3}(?:,\d{3})+/;
const LONG_DIGITS = 5;
const NUMBER_ROW =
  /(?:(?:\d{2,}(?:\.\d+)?|\d\.\d+)(?![年月日時代章節条巻号番])[^\d\s、・,./]{1,4}[、・]\s*[^\d、・,./]{0,6}){2,}(?:\d{2,}|\d\.\d)/;

function manyDigits(title: string): boolean {
  const plain = title.normalize("NFKC").replace(NAMED_NUMBER, "#");
  const long = [...plain.matchAll(/\d[\d,.]*/g)].some((found) => {
    const [number] = found;
    const rest = plain.slice(found.index + number.length);
    return (
      number.replaceAll(/\D/g, "").length >= LONG_DIGITS &&
      (THOUSANDS.test(number) || /^(?![号番])[\p{sc=Han}ァ-ヶ%]/u.test(rest))
    );
  });
  return long || NUMBER_ROW.test(plain);
}

/** 題は声でも読むので、wakarium の speakable.ts と同じ形を断る。食い違うと、送ってから断られる */
export function speechFaults(title: string): readonly SpeechFault[] {
  const spoken = title.replace(RUBY, "");
  const shaped = SHAPES.filter(([, shape]) => shape.test(spoken)).map(([fault]) => fault);
  return manyDigits(title) ? [...shaped, "titleNumber"] : shaped;
}

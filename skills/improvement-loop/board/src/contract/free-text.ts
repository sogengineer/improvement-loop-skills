/** エージェントや人が書いた自由文。比べて分岐できないように中身を隠し、字にできるのは Prose だけにする */
export class FreeText {
  readonly #text: string;

  constructor(text: string) {
    this.#text = text;
  }

  /** 中身を字にする口。呼んでよいのは parts/Prose.tsx だけ（lint が止める） */
  reveal(): string {
    return this.#text;
  }

  /** 探す口。中身を出さずに含むかだけを返す。呼んでよいのは domain/views/done.view.ts だけ（lint が止める） */
  mentions(query: string): boolean {
    const folded = (text: string): string => text.normalize("NFKC").toLowerCase();
    return folded(this.#text).includes(folded(query));
  }
}

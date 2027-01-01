import { describe, expect, it } from "vitest";
import { copyOf } from "@/interface/copy/ui-copy";

const DECIDED = ["audience.who", "audience.knows", "message", "include", "title", "example", "length", "pictures"];

describe.each(["ja", "en"] as const)("おまかせで決めたことの見出し（%s）", (language) => {
  const { madeFieldName } = copyOf(language);

  it("道具が書く欄は、内部の名でなく画面の言葉で読める", () => {
    const names = DECIDED.map(madeFieldName);
    expect(names.filter((name, at) => name === DECIDED[at])).toEqual([]);
    expect(new Set(names).size).toBe(DECIDED.length);
    expect(names).not.toContain(madeFieldName("unknown-field"));
  });
});

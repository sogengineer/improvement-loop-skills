import { describe, expect, it } from "vitest";
import { FreeText } from "@/contract/free-text";
import type { MakeOrder, MakeVoice } from "@/contract/loop-board.types";
import {
  AUTO,
  edited,
  flatOrder,
  MAIN_FIELDS,
  MORE_FIELDS,
  type OrderSeed,
  orderFaults,
  orderRows,
  originOf,
  splittable,
  startOf,
  wireOrder,
  withRefused,
} from "@/domain/make-order";

const last: MakeOrder = {
  audience: { who: "開発者", knows: ["Go"] },
  message: "前の伝えたいこと",
  include: [{ id: "1", text: "速さ" }],
  avoid: ["値段"],
  title: "一覧の読みが速くなりました",
  voice: { speaker: "3", name: "声A" },
  speed: 1.1,
  example: "例",
  note: "注",
};
const voices: readonly MakeVoice[] = [{ speaker: "3", name: "声A", license: "x" }];
const seed = (over: Partial<OrderSeed> = {}): OrderSeed => ({
  repo: "o/r",
  number: 1,
  summary: "速くした。",
  last: null,
  ...over,
});
const previous = (number: number) => ({ repo: "o/r", number, order: last });

describe("声の欄の出どころ", () => {
  it("声と速さの片方を直したら「決めた」、直していなければ引き継いだ出どころを出す", () => {
    const start = startOf(seed({ last: previous(1) }));
    const shown = (edits: Parameters<typeof edited>[1]) => {
      const { origins } = edited(start, edits);
      return originOf((field) => origins[field], "voice");
    };
    expect([shown({}), shown({ speed: 0.9 }), shown({ voice: null }), shown({ voice: null, speed: null })]).toEqual([
      "previous",
      "chosen",
      "previous",
      "auto",
    ]);
    expect(originOf((field) => start.origins[field], "who")).toBe("previous");
  });
});

describe("欄の並び", () => {
  it("手前に6つ、奥に4つで、長さの欄は無い", () => {
    expect([...MAIN_FIELDS]).toEqual(["who", "message", "include", "title", "voice", "speed"]);
    expect([...MORE_FIELDS]).toEqual(["knows", "avoid", "example", "note"]);
    expect(orderRows(startOf(seed()), []).map((row) => row.field)).toEqual([...MAIN_FIELDS, ...MORE_FIELDS]);
  });

  it("どの欄もおまかせに戻せて、戻した値は null（触れないことは空）。直した欄は決めたになる", () => {
    const start = startOf(seed({ last: previous(1) }));
    const reset = edited(start, AUTO);
    expect(reset.value).toEqual(AUTO);
    expect(new Set(Object.values(reset.origins))).toEqual(new Set(["auto"]));
    expect(edited(start, { who: "初めての人" }).origins).toMatchObject({ who: "chosen", message: "previous" });
  });
});

describe("初めの値と出どころ", () => {
  const long = "あ".repeat(61);
  const fits = "あ".repeat(60);
  const cases = [
    ["直前なし・60字まで", null, fits, fits, "pr", "auto"],
    ["直前なし・61字", null, long, null, "auto", "auto"],
    ["直前なし・概要なし", null, "", null, "auto", "auto"],
    ["別の PR・60字まで", previous(2), fits, fits, "pr", "previous"],
    ["別の PR・61字", previous(2), long, null, "auto", "previous"],
    ["同じ PR・60字まで", previous(1), fits, "前の伝えたいこと", "previous", "previous"],
    ["同じ PR・61字", previous(1), long, "前の伝えたいこと", "previous", "previous"],
  ] as const;
  for (const [name, given, summary, message, origin, who] of cases) {
    it(name, () => {
      const start = startOf(seed({ summary, last: given }));
      expect([start.value.message, start.origins.message, start.origins.who]).toEqual([message, origin, who]);
    });
  }

  it("別の PR は見る人・知っていること・声・速さだけを引き継ぐ", () => {
    const { value, origins } = startOf(seed({ last: previous(2), summary: "" }));
    expect(value).toEqual({ ...AUTO, who: "開発者", knows: ["Go"], voice: last.voice, speed: 1.1 });
    expect([origins.title, origins.avoid]).toEqual(["auto", "auto"]);
  });

  it("別のリポジトリの同じ番号は、別の PR", () => {
    expect(startOf(seed({ last: { ...previous(1), repo: "o/x" } })).value.title).toBeNull();
  });

  it("同じ PR は全部を引き継ぎ、送る形に戻すと同じ注文になる", () => {
    expect(wireOrder(startOf(seed({ last: previous(1) })).value)).toEqual(last);
  });

  it("空の字はおまかせにして送り、空の並びは並びのまま送る", () => {
    const sent = wireOrder({ ...AUTO, who: " ", message: "", title: "", example: "", note: "", knows: [] });
    expect(sent).toEqual({ ...wireOrder(AUTO), audience: { who: null, knows: [] } });
    expect(flatOrder({ ...last, avoid: null }).avoid).toEqual([]);
  });
});

describe("頼む前に分かる無理", () => {
  const kinds = (over: Partial<typeof AUTO>, list = voices) =>
    orderFaults({ ...AUTO, ...over }, list).map((fault) => fault.kind);
  const items = (n: number) => Array.from({ length: n }, (_, i) => ({ id: String(i), text: "a" }));

  it("必ず入れることは3つまで", () => {
    expect(kinds({ include: items(3) })).toEqual([]);
    expect(kinds({ include: items(4) })).toEqual(["includeMany"]);
  });

  it("題は14〜24字", () => {
    expect(kinds({ title: "あ".repeat(13) })).toEqual(["titleLength"]);
    expect(kinds({ title: "あ".repeat(14) })).toEqual([]);
    expect(kinds({ title: "あ".repeat(24) })).toEqual([]);
    expect(kinds({ title: "あ".repeat(25) })).toEqual(["titleLength"]);
  });

  it("題は14字までの2行に、語の途中で切らずに分けられる", () => {
    expect(splittable("a".repeat(20))).toBe(false);
    expect(kinds({ title: "a".repeat(20) })).toEqual(["titleSplit"]);
    expect(splittable(`${"a".repeat(12)} ${"b".repeat(8)}`)).toBe(true);
    expect(splittable(`${"あ".repeat(6)}${"。".repeat(14)}`)).toBe(false);
    expect(splittable(`${"あ".repeat(4)}${"（".repeat(1)}`)).toBe(true);
  });

  it("触れない言葉は、題と必ず入れることに入れられない", () => {
    const title = "ＡＰＩの読みが速くなりました";
    expect(kinds({ title, avoid: ["api", " "] })).toEqual(["avoided"]);
    expect(kinds({ include: [{ id: "1", text: "値段の話" }], avoid: ["値段"] })).toEqual(["avoided"]);
    expect(kinds({ title: "rapid に読めるようになりました", avoid: ["api", "a.b"] })).toEqual([]);
  });

  it("wakarium が断る字数と個数は、送る前にその欄で断る", () => {
    for (const [field, most] of [
      ["who", 40],
      ["message", 60],
      ["example", 100],
      ["note", 300],
    ] as const) {
      expect(kinds({ [field]: "あ".repeat(most) })).toEqual([]);
      expect(kinds({ [field]: "あ".repeat(most + 1) })).toEqual(["tooLong"]);
    }
    const words = (n: number) => Array.from({ length: n }, () => "a");
    expect(kinds({ knows: words(10), avoid: [] })).toEqual([]);
    expect(kinds({ knows: words(11) })).toEqual(["tooMany"]);
    expect(kinds({ avoid: words(11) })).toEqual(["tooMany"]);
  });

  it("触れない言葉は、伝えたいこと・具体例・見る人にも入れられない", () => {
    for (const field of ["message", "example", "who"] as const) {
      expect(kinds({ [field]: "値段の話", avoid: ["値段"] })).toEqual(["avoided"]);
    }
  });

  it("題は声でも読むので、括弧書き・箇条書き・コード・長い数・指す先の無い言葉を断る", () => {
    for (const [title, kind] of [
      ["一覧の読み（新版）が速くなりました", "titleBracket"],
      ["・一覧の読みが速くなりました話", "titleList"],
      ["a=>b の形で読みが速くなりました", "titleCode"],
      ["利用者が12,000人を超えた話です", "titleNumber"],
      ["利用者が12000人を超えた話になります", "titleNumber"],
      ["こちら側の読みが速くなりました", "titlePronoun"],
    ] as const) {
      expect(kinds({ title }), title).toContain(kind);
    }
    expect(kinds({ title: "内側の読みが2026年に速くなりました" })).toEqual([]);
  });

  it("画面が知らない決まりで断られても、その欄に出る", () => {
    const refused = ["audience.who", "title", "order_id"].map((field) => ({ field, message: new FreeText("m") }));
    expect(withRefused([], refused).map((fault) => fault.field)).toEqual(["who", "title"]);
    const known = [{ field: "title", kind: "titleLength" }] as const;
    expect(withRefused(known, refused).map((fault) => fault.kind)).toEqual(["titleLength", "refused"]);
  });

  it("選んだ声がいまのエンジンに無ければ頼めない。一覧がまだ無ければ判断しない", () => {
    const voice = { speaker: "3", name: "声B" };
    expect(kinds({ voice })).toEqual(["voiceGone"]);
    expect(kinds({ voice: { speaker: "3", name: "声A" } })).toEqual([]);
    expect(kinds({ voice }, [])).toEqual([]);
    expect(orderRows(startOf(seed()), orderFaults({ ...AUTO, voice }, voices))[4]?.faults).toHaveLength(1);
  });
});

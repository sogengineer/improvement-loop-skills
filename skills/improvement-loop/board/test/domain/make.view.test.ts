import { describe, expect, it } from "vitest";
import { FreeText } from "@/contract/free-text";
import { parseMake } from "@/contract/loop-board.schema";
import type { Make, PullDetail, Theme } from "@/contract/loop-board.types";
import { type MakeBoard, NO_MAKE } from "@/domain/make";
import { NO_VIDEO, videoKey } from "@/domain/video";
import { type MakeLook, makeView } from "@/domain/views/make.view";
import readyMake from "../fixtures/ready.make.json";
import { loopOf, NOW, prWith, themeOf, themePullsWith } from "../support/boards";

const item = { loop: "k", lane: "a" };
const seed = themeOf(loopOf("scene1"), "awaiting_merge");
const theme = (over: Partial<Theme> = {}): Theme => ({ ...seed, lane: "a", prs: [prWith()], ...over });
const pulls = (over: Readonly<Record<string, unknown>> = {}): readonly PullDetail[] =>
  themePullsWith({ repo: "example/ouchi-app", number: 1, head: "aaa", state: "open", ...over }).pulls;
type Raw = Readonly<Record<string, unknown>>;
const job = readyMake.made;
const make = (over: Raw = {}): Make => {
  const read = parseMake({ ...readyMake, ...over });
  if (read.kind !== "ok") {
    throw new Error(read.kind);
  }
  return read.make;
};
const board = (over: Raw = {}, more: Partial<MakeBoard> = {}): MakeBoard => ({ ...NO_MAKE, data: make(over), ...more });
const look = (over: Partial<MakeLook> = {}): MakeLook => ({
  item,
  theme: theme(),
  loops: [{ key: "k", themes: [theme()], past: [] }],
  app: true,
  pulls: pulls(),
  candidates: ["条件"],
  video: NO_VIDEO,
  make: board(),
  now: NOW,
  ...over,
});
const view = (over: Partial<MakeLook> = {}) => makeView(look(over));
const idle = { status: "idle", made: null, next: null };
const next = (over: Raw = {}) => ({ ...job, id: "n1", notes: null, ...over });
const failure = (kind: string, resumable = true) => ({ kind, field: "", message: "理由", resumable });

describe("欄を出す状態", () => {
  it("マージ待ちとマージ済みの PR に、注文の要約と頼む操作を出す", () => {
    for (const state of ["awaiting_merge", "merged"] as const) {
      const found = view({ theme: theme({ state }), make: board(idle) });
      expect(found?.acts).toEqual(["ask", "customize"]);
      expect(found?.form.rows.map((row) => row.origin)).toContain("previous");
      expect(found?.form.candidates).toEqual(["条件"]);
    }
  });

  it("進行中・打ち切り・閉じた PR・PR の無い要求・様子がまだの間は出さない", () => {
    const none = board(idle);
    expect(view({ theme: theme({ state: "running" }), make: none })).toBeNull();
    expect(view({ theme: theme({ state: "abandoned" }), make: none })).toBeNull();
    expect(view({ pulls: pulls({ state: "closed" }), make: none })).toBeNull();
    expect(view({ theme: theme({ prs: [] }), make: none })).toBeNull();
    expect(view({ pulls: [], make: none })).toBeNull();
    expect(view({ app: null, make: none })).toBeNull();
    expect(view({ make: NO_MAKE })).toBeNull();
  });

  it("直した欄は注文に入り、無理があれば返す", () => {
    const edits = { [videoKey(item, 1)]: { title: "短い" } };
    const found = view({ make: board(idle, { edits }) });
    expect(found?.form.order.title).toBe("短い");
    expect(found?.form.faults.map((fault) => fault.kind)).toEqual(["titleLength"]);
  });

  it("断られた欄の理由は、断られた PR の欄にだけ出る", () => {
    const faults = [{ field: "audience.who", message: new FreeText("理由") }];
    const kinds = (key: string) =>
      view({ make: board(idle, { refused: { key, faults } }) })?.form.faults.map((fault) => fault.kind);
    expect(kinds(videoKey(item, 1))).toContain("refused");
    expect(kinds(videoKey(item, 2))).not.toContain("refused");
  });

  it("知らせは同じ PR の物だけを出す", () => {
    const note = { kind: "refused", why: "busy" } as const;
    expect(view({ make: board({}, { note: { ...note, key: videoKey(item, 1) } }) })?.note).not.toBeNull();
    expect(view({ make: board({}, { note: { ...note, key: videoKey(item, 0) } }) })?.note).not.toBeNull();
    expect(view({ make: board({}, { note: { ...note, key: "x" } }) })?.note).toBeNull();
  });
});

describe("断られた注文", () => {
  it("作りかけがあっても、欄には後から頼んで断られた直前の注文が出る", () => {
    const order = { ...job.order, title: "断られた後も欄に残っている題です" };
    const stopped = { status: "stopped", made: null, next: next(), last: { ...job, order } };
    expect(view({ make: board(stopped) })?.form.order.title).toBe(order.title);
  });
});

describe("作っている間", () => {
  const working = (step: string | null, startedAt = NOW - 150_000) =>
    view({
      make: board({
        status: "working",
        made: null,
        next: next(step === null ? {} : { progress: { step, startedAt } }),
      }),
    });

  it("5つの手順を4つの行にまとめ、経った分を出す", () => {
    const rows = ["reading", "script", "voice", "drawing", "rendering"].map((step) => {
      const body = working(step)?.body;
      return body?.kind === "working" ? body.progress.row : null;
    });
    expect(rows).toEqual([0, 0, 1, 2, 3]);
    expect(working("voice")?.body).toEqual({ kind: "working", progress: { row: 1, minutes: 2 } });
    expect(working("voice", NOW + 90_000)?.body).toMatchObject({ progress: { minutes: 0 } });
    expect(working(null)?.body).toMatchObject({ progress: { row: null, minutes: null } });
    expect(working(null)?.acts).toEqual(["reorder", "drop"]);
    expect(working(null)?.id).toBe("n1");
  });
});

describe("止まったとき", () => {
  const stopped = (kind: string, resumable = true) =>
    view({ make: board({ status: "stopped", made: null, next: next({ failure: failure(kind, resumable) }) }) });

  it("理由と続きの操作を出し、声が無いときは選び直す", () => {
    expect(stopped("quota")?.acts).toEqual(["continue", "reorder", "drop"]);
    expect(stopped("voice_unavailable", false)?.acts).toEqual(["reselect", "drop"]);
    expect(stopped("mystery")?.body).toMatchObject({ stop: { kind: "internal" } });
    expect(view({ make: board({ status: "stopped", made: null, next: next() }) })).toMatchObject({
      body: { kind: "stopped", stop: null },
      acts: ["continue", "reorder", "drop"],
    });
  });
});

describe("できた動画", () => {
  it("違う所と決めたことの数と中身、場面の時刻を持つ", () => {
    const body = view()?.body;
    if (body?.kind !== "made") {
      throw new Error("できていない");
    }
    const [difference] = body.notes.differences;
    expect([difference?.asked, difference?.did, difference?.why].every((text) => text !== undefined)).toBe(true);
    expect([body.notes.differences.length, body.notes.decided.length, body.notes.unchecked.length]).toEqual([1, 1, 1]);
    expect(body.notes.scenes.map(({ at, time }) => [at, time])).toEqual([
      [0, "0:00"],
      [65.5, "1:05"],
    ]);
    expect(body.src).toBe("make.mp4?id=m1");
    expect(view()?.acts).toEqual(["attach", "reorder", "drop"]);
    const bare = view({ make: board({ made: { ...job, notes: null } }) })?.body;
    expect(bare?.kind === "made" ? bare.notes.scenes : null).toEqual([]);
  });

  it("作り始めた後に head が変わったときだけ知らせる", () => {
    const moved = (given: readonly PullDetail[], head = "aaa") => {
      const body = view({ pulls: given, make: board({ made: { ...job, head } }) })?.body;
      return body?.kind === "made" ? body.headMoved : null;
    };
    expect([moved(pulls()), moved(pulls({ head: "bbb" })), moved(pulls(), "")]).toEqual([false, true, false]);
  });

  it("ブラウザ版には付ける操作が無い", () => {
    expect(view({ app: false })?.acts).toEqual(["reorder", "drop"]);
  });

  it("作り直す間は前の動画を見られて付けられず、やめる操作がある", () => {
    const found = view({ make: board({ status: "remaking", next: next() }) });
    expect(found?.body).toMatchObject({ kind: "made", attach: null, unfinished: true, progress: { row: null } });
    expect(view()?.body).toMatchObject({ unfinished: false });
    expect(found?.acts).toEqual(["reorder", "stop", "drop"]);
  });

  it("作り直しが止まったら、作りかけを消す確かめを挟んで付けられる", () => {
    const found = view({ make: board({ status: "remakeStopped", next: next({ failure: failure("timeout") }) }) });
    expect(found?.body).toMatchObject({ attach: "confirmStop", stop: { kind: "timeout" }, progress: null });
    expect(found?.acts).toEqual(["attach", "continue", "reorder", "stop", "drop"]);
  });

  it("閉じた PR と付けられる要求から外れた PR には、理由と消す操作だけが残る", () => {
    for (const [over, why] of [
      [{ pulls: pulls({ state: "closed" }) }, "closed"],
      [{ theme: theme({ state: "abandoned" }) }, "left"],
    ] as const) {
      const found = view(over);
      expect([found?.body, found?.acts]).toEqual([{ kind: "blocked", why }, ["drop"]]);
    }
  });
});

describe("ほかの PR の動画", () => {
  const other = (over: Raw) => board({ made: { ...job, ...over } });

  it("どの PR の物かと、開く・消す操作を出す", () => {
    const holding = (key: string) => [{ key, themes: [theme({ prs: [prWith({ number: 2 })] })], past: [] }];
    const found = view({ make: other({ number: 2 }), loops: holding("k") });
    expect(found?.body).toEqual({
      kind: "other",
      repo: "example/ouchi-app",
      number: 2,
      open: { item: { loop: "k", lane: "a" }, href: "#view=done&item=a&in=k" },
    });
    expect(found?.acts).toEqual(["open", "drop"]);
    const far = view({ make: other({ number: 2, loop: "z" }), loops: holding("z") });
    expect(far?.body).toMatchObject({ open: { href: "#view=done&item=a&in=z" } });
    expect(far?.acts).toEqual(["open", "drop"]);
  });

  it("一覧から消えた PR と読めないループの PR は、消すだけ", () => {
    for (const over of [{ number: 9 }, { number: 9, loop: "z" }, { repo: "o/x" }]) {
      expect(view({ make: other(over) })?.acts, JSON.stringify(over)).toEqual(
        over.repo === undefined ? ["drop"] : ["open", "drop"],
      );
    }
  });

  it("付けられない PR では出さない", () => {
    expect(view({ make: other({ number: 2 }), theme: theme({ state: "running" }) })).toBeNull();
  });

  it("PR が2つあれば選べる", () => {
    const two = [...pulls(), ...pulls({ number: 2 })];
    expect(view({ pulls: two })?.choices).toEqual([1, 2]);
  });
});

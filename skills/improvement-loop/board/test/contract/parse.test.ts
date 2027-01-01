import { describe, expect, it } from "vitest";
import { z } from "zod";
import { FreeText } from "@/contract/free-text";
import {
  parseChangeReply,
  parseConflicts,
  parseLoopBoard,
  parseMake,
  parseMakeReply,
  parsePulls,
  parseSendReply,
  parseSteerDrafts,
  parseSteerReply,
  parseTalkReply,
  parseTalks,
  parseThemeDetail,
  parseThemePulls,
  parseVideoJobs,
  parseVideoReply,
} from "@/contract/loop-board.schema";
import readyMake from "../fixtures/ready.make.json";
import {
  boardOf,
  detailOf,
  loopOf,
  NAMES,
  pullsOf,
  RAW,
  rawConflicts,
  rawCopy,
  rawDetail,
  rawPulls,
  rawRunningRound,
  runningRound,
  themePullsOf,
  themePullsWith,
} from "../support/boards";

/** 自由文を字に戻して、JSON の見本と比べられる形にする */
function plain(value: unknown): unknown {
  if (value instanceof FreeText) {
    return value.reveal();
  }
  if (Array.isArray(value)) {
    return value.map(plain);
  }
  if (typeof value === "object" && value !== null) {
    return Object.fromEntries(Object.entries(value).map(([k, v]) => [k, plain(v)]));
  }
  return value;
}

/** FreeText に包まれた欄の名前を全部集める */
function wrapped(value: unknown, key: string, out: Set<string>): Set<string> {
  if (value instanceof FreeText) {
    out.add(key);
  } else if (Array.isArray(value)) {
    for (const v of value) {
      wrapped(v, key, out);
    }
  } else if (typeof value === "object" && value !== null) {
    for (const [k, v] of Object.entries(value)) {
      wrapped(v, k, out);
    }
  }
  return out;
}

const kindOf = (input: unknown): string => parseLoopBoard(input).kind;

/** 写した値の、道でたどった先の欄を差し替える */
function replaced(copy: Record<string, unknown>, path: readonly (string | number)[], value: unknown): unknown {
  let at: unknown = copy;
  for (const step of path.slice(0, -1)) {
    at = Reflect.get(Object(at), step);
  }
  Reflect.set(Object(at), path.at(-1) ?? "", value);
  return copy;
}

const changed = (name: string, path: readonly (string | number)[], value: unknown): unknown =>
  replaced(rawCopy(name), path, value);

/** 見本の JSON を、読んだ後の形（view を平らにして種類を付けた形）にする */
function flattened(raw: Record<string, unknown>): unknown {
  const loops = z
    .array(z.looseObject({ view: z.record(z.string(), z.unknown()).nullable() }))
    .parse(raw["loops"])
    .map(({ view, ...head }) => (view === null ? { kind: "unreadable", ...head } : { kind: "read", ...head, ...view }));
  return { ...raw, loops };
}

const LOOP = ["loops", 0] as const;
const VIEW = [...LOOP, "view"] as const;

const firstTheme = (parsed: ReturnType<typeof parseLoopBoard>) => {
  const [loop] = parsed.kind === "ok" ? parsed.board.loops : [];
  return loop?.kind === "read" ? loop.themes[0] : undefined;
};

describe("画面の契約は見本を過不足なく読む", () => {
  for (const name of NAMES) {
    it(`${name}: 読めて、全部の欄が残る`, () => {
      expect(plain(boardOf(name))).toEqual(flattened(rawCopy(name)));
    });
  }

  it("running-round: 読めて、全部の欄が残る", () => {
    expect(plain(runningRound())).toEqual(flattened(rawRunningRound()));
  });

  it("view が無いループは、読めないループにする", () => {
    expect(boardOf("scene2").loops.map((l) => l.kind)).toEqual(["read", "read", "read", "unreadable"]);
  });

  it("ループが1つも無くても読む", () => {
    expect(kindOf(changed("scene1", ["loops"], []))).toBe("ok");
  });

  it("自由文として包む欄の一覧", () => {
    const details = [detailOf("returned"), detailOf("asking")];
    const from = [{ kind: "steering", from: { kind: "you", at: null }, items: ["字"], count: 1, more: 0 }];
    const given = replaced(rawDetail("asking"), ["handoffs", 0, "received"], from);
    const steered = parseThemeDetail(given);
    expect(steered.kind).toBe("ok");
    const talked = [
      parseTalkReply(200, { say: "答え", draft: { title: "題", change: "字", criteria: ["条件"] } }),
      parseTalkReply(502, { result: "failed", why: "知らせ" }),
    ];
    const found = [...NAMES.map(boardOf), runningRound(), steered, ...details, ...talked].reduce(
      (out, read) => wrapped(read, "", out),
      new Set<string>(),
    );
    const allowed = [
      "abandonedWhy",
      "commits",
      "criteria",
      "effect",
      "items",
      "name",
      "premise",
      "reconsider",
      "summary",
      "text",
      "title",
      "why",
    ];
    expect([...found].filter((key) => !allowed.includes(key))).toEqual([]);
    expect([...found]).toEqual(
      expect.arrayContaining([
        "title",
        "premise",
        "effect",
        "why",
        "reconsider",
        "summary",
        "criteria",
        "items",
        "commits",
        "text",
      ]),
    );
  });

  it("ループとプロジェクトとリポジトリの名は字のまま", () => {
    const loop = loopOf("scene1");
    expect([loop.name, loop.project.name, loop.repo.name].map((v) => typeof v)).toEqual(["string", "string", "string"]);
  });

  it("abandonedWhy も包む", () => {
    const filled = parseLoopBoard(changed("scene1", [...VIEW, "themes", 0, "abandonedWhy"], "理由"));
    expect(firstTheme(filled)?.abandonedWhy).toBeInstanceOf(FreeText);
  });

  it("リンクは http と https だけを残す", () => {
    const pr = { number: 1, url: "javascript:alert(1)", state: "open", checks: "passed", order: 1, after: [] };
    expect(firstTheme(parseLoopBoard(changed("scene1", [...VIEW, "themes", 0, "prs"], [pr])))?.prs[0]?.url).toBeNull();
  });

  const unknown: readonly (readonly (string | number)[])[] = [
    ["round", "phase"],
    ["runner", "state"],
    ["themes", 0, "state"],
    ["themes", 0, "step"],
    ["steps", 0, "id"],
  ];
  for (const path of unknown) {
    it(`知らない値は断る: ${path.join(".")}`, () => {
      expect(kindOf(changed("scene1", [...VIEW, ...path], "mystery"))).toBe("badShape");
    });
  }

  it("番の種類と中身が食い違えば断る", () => {
    const turn = { lane: "r1/a", at: 0, kind: "question", question: null, escalation: null };
    expect(kindOf(changed("scene1", [...VIEW, "roundTurns"], [turn]))).toBe("badShape");
  });

  it("欄が欠けたら断る", () => {
    for (const path of [[...VIEW, "themes"], [...VIEW, "startedAt"], [...LOOP, "view"], [...LOOP, "name"], ["now"]]) {
      expect(kindOf(changed("scene1", path, undefined)), path.join(".")).toBe("badShape");
    }
  });

  it("版が違えば形が新しいと分け、版が無ければ形の違いとする", () => {
    expect(kindOf(changed("scene1", ["schema"], 3))).toBe("newerSchema");
    expect(kindOf(changed("scene1", ["schema"], 1))).toBe("newerSchema");
    expect(kindOf(null)).toBe("badShape");
    expect(RAW.size).toBe(NAMES.length);
  });
});

describe("theme.json の契約", () => {
  const detailKind = (path: readonly (string | number)[], value: unknown): string =>
    parseThemeDetail(replaced(rawDetail("asking"), path, value)).kind;

  for (const name of ["returned", "asking"] as const) {
    it(`${name}: 読めて、全部の欄が残る`, () => {
      const raw = rawDetail(name);
      expect(plain(detailOf(name))).toEqual({ ...raw, candidates: raw["criteria"] });
    });
  }

  it("設計の前の条件の null と、空の配列を区別する", () => {
    for (const criteria of [null, []]) {
      const parsed = parseThemeDetail(replaced(rawDetail("asking"), ["criteria"], criteria));
      expect(parsed.kind === "ok" ? parsed.detail.criteria : "").toEqual(criteria);
    }
  });

  const unknown: readonly (readonly (string | number)[])[] = [
    ["path", 0, "state"],
    ["path", 0, "step"],
    ["handoffs", 0, "who", "kind"],
    ["handoffs", 0, "received", 0, "kind"],
    ["handoffs", 0, "received", 0, "from", "kind"],
    ["handoffs", 0, "end"],
    ["handoffs", 0, "back"],
  ];
  for (const path of unknown) {
    it(`知らない値は断る: ${path.join(".")}`, () => {
      expect(detailKind(path, "mystery")).toBe("badShape");
    });
  }

  it("受け渡しの数が、道の済みと今の駅の数と違えば断る", () => {
    expect(detailKind(["handoffs"], [])).toBe("badShape");
    expect(detailKind(["path", 4, "state"], "done")).toBe("badShape");
  });

  it("先の駅か番号の無いステップから来た物は断り、自分の番号までは通す", () => {
    const from = ["handoffs", 1, "received", 0, "from", "at"] as const;
    for (const at of [2, -1, null]) {
      expect(detailKind(from, at)).toBe("badShape");
    }
    expect(detailKind(from, 1)).toBe("ok");
    expect(detailKind(["handoffs", 1, "sent", 0, "from"], { kind: "step", at: 2 })).toBe("badShape");
    expect(detailKind(["handoffs", 1, "sent", 0, "from"], { kind: "you", at: null })).toBe("ok");
  });

  it("版が違えば形が新しいと分ける", () => {
    expect(detailKind(["schema"], 3)).toBe("newerSchema");
    expect(parseThemeDetail(null).kind).toBe("badShape");
  });
});

describe("pulls.json と pull.json の契約", () => {
  it("一覧の口は全部の欄が残る", () => {
    expect(pullsOf()).toEqual(rawPulls("pulls"));
  });

  it("詳しい口は、題と検査の名を自由文で包み、本文を部分に分ける", () => {
    const [pull] = themePullsOf().pulls;
    expect(pull?.title).toBeInstanceOf(FreeText);
    expect(pull?.runs.map((run) => run.name.reveal())).toEqual(["build", "test", "types"]);
    expect(plain(pull?.body)).toEqual([
      { kind: "text", text: "## 何を変えたか\n\n- 読み取りが失敗した枚があっても、次の枚で金額を拾う" },
      {
        kind: "fold",
        title: "背景",
        parts: [{ kind: "text", text: "失敗した枚の金額が、明細に残りませんでした。" }],
      },
    ]);
  });

  it("リンクは http と https だけを残す", () => {
    for (const [name, parse] of [
      ["pulls", parsePulls],
      ["pull", parseThemePulls],
    ] as const) {
      const parsed = parse(replaced(rawPulls(name), ["pulls", 0, "url"], "javascript:alert(1)"));
      expect(parsed.kind === "ok" ? parsed.pulls.pulls[0]?.url : "").toBeNull();
    }
  });

  it("版違いと形違いと知らない値を分ける", () => {
    for (const [name, parse] of [
      ["pulls", parsePulls],
      ["pull", parseThemePulls],
    ] as const) {
      expect(parse(replaced(rawPulls(name), ["schema"], 3)).kind).toBe("newerSchema");
      expect(parse(null).kind).toBe("badShape");
      for (const key of ["state", "conflict", "checks"]) {
        expect(parse(replaced(rawPulls(name), ["pulls", 0, key], "mystery")).kind, key).toBe("badShape");
      }
    }
  });

  it("探す口は、全角と大文字をそろえて部分一致し、空の字はいつも当たる", () => {
    const text = new FreeText("ＡＩ の Loop を直す");
    expect([text.mentions("ai"), text.mentions("loop"), text.mentions(""), text.mentions("x")]).toEqual([
      true,
      true,
      true,
      false,
    ]);
  });
});

describe("解説動画の口の契約", () => {
  const job = { number: 1, turn: 1, act: "attach", working: false, result: "done", others: "", refused: "", said: "" };

  it("pull.json は動画の有無を持ち、知らない値は断る", () => {
    expect(themePullsOf().pulls[0]?.video).toBe("none");
    expect(parseThemePulls(replaced(rawPulls("pull"), ["pulls", 0, "video"], "mystery")).kind).toBe("badShape");
  });

  it("様子の口は、gh の字を自由文で包み、版と形を分ける", () => {
    const parsed = parseVideoJobs({ schema: 2, jobs: [{ ...job, said: "断り" }] });
    expect(parsed.kind === "ok" ? parsed.jobs[0]?.said.reveal() : "").toBe("断り");
    expect(parseVideoJobs({ schema: 3, jobs: [] }).kind).toBe("newerSchema");
    expect(parseVideoJobs({ schema: 2, jobs: [{ ...job, result: "mystery" }] }).kind).toBe("badShape");
  });

  it("送る口の返りは、番号と中身が合うときだけ受ける", () => {
    const review = { pick: "ab", name: "a.mp4", size: 3, public: true };
    const picked = parseVideoReply(200, review);
    expect(picked.kind === "review" ? [picked.review.pick, picked.review.name.reveal()] : []).toEqual(["ab", "a.mp4"]);
    expect(parseVideoReply(200, { result: "canceled" })).toEqual({ kind: "canceled" });
    expect(parseVideoReply(202, { result: "started" })).toEqual({ kind: "started" });
    expect(parseVideoReply(200, { result: "recorded" })).toEqual({ kind: "recorded" });
    for (const why of ["notMp4", "empty", "tooLarge", "broken", "closed", "oldGh", "busy", "unreadable", "noPick"]) {
      expect(parseVideoReply(409, { result: why })).toEqual({ kind: "refused", why });
    }
    expect(parseVideoReply(409, { result: "mystery" })).toEqual({ kind: "lost", result: "failed" });
    expect(parseVideoReply(500, { result: "failed" })).toEqual({ kind: "lost", result: "failed" });
    expect(parseVideoReply(403, null)).toEqual({ kind: "lost", result: "refused" });
    expect(parseVideoReply(200, { ...review, pick: "" })).toEqual({ kind: "lost", result: "failed" });
  });
});

describe("conflict.json の契約", () => {
  const raw = (): Record<string, unknown> => ({ ...rawConflicts() });

  it("見本は読めて、全部の欄が残り、題だけを自由文で包む", () => {
    const parsed = parseConflicts(raw());
    expect(plain(parsed.kind === "ok" ? parsed.conflicts : null)).toEqual(raw());
    expect([...wrapped(parsed, "", new Set())].toSorted((a, b) => a.localeCompare(b))).toEqual(["mine", "theirs"]);
  });

  it("版違いと形違いを分け、欄が欠けたら断る", () => {
    expect(parseConflicts({ ...raw(), schema: 3 }).kind).toBe("newerSchema");
    expect(parseConflicts(null).kind).toBe("badShape");
    for (const path of [["known"], ["pulls", 0, "movedAt"], ["pulls", 0, "files", 0, "path"]]) {
      expect(parseConflicts(replaced(raw(), path, undefined)).kind, path.join(".")).toBe("badShape");
    }
  });
});

describe("送る口の返り", () => {
  const cases = [
    [200, { result: "recorded" }, "recorded"],
    [409, { result: "gone" }, "gone"],
    [409, { result: "busy" }, "busy"],
    [500, { result: "not_started" }, "not_started"],
    [500, { result: "failed" }, "failed"],
    [400, { result: "refused" }, "refused"],
    [403, null, "refused"],
    [413, null, "refused"],
    [415, "text", "refused"],
    [200, { result: "gone" }, "failed"],
    [200, null, "failed"],
    [500, { result: "mystery" }, "failed"],
  ] as const;
  for (const [status, body, result] of cases) {
    it(`${String(status)} ${JSON.stringify(body)} は ${result}`, () => {
      expect(parseSendReply(status, body)).toBe(result);
    });
  }
});

describe("PR へ書く口の返り", () => {
  const words: Readonly<Record<string, readonly number[]>> = {
    recorded: [200],
    started: [202],
    refused: [400, 403, 413, 415],
    closed: [409],
    moved: [409],
    busy: [409],
    failed: [500],
  };
  const statuses = [200, 202, 400, 403, 409, 413, 415, 500];
  const fallback = (status: number): string => ([400, 403, 413, 415].includes(status) ? "refused" : "failed");

  it("番号と語の組が合うときだけ語を返す", () => {
    const cases = statuses.flatMap((status) => Object.entries(words).map((entry) => [status, ...entry] as const));
    for (const [status, word, codes] of cases) {
      const expected = codes.includes(status) ? word : fallback(status);
      expect(parseChangeReply(status, { result: word }), `${String(status)} ${word}`).toBe(expected);
    }
  });

  it("本文が無い・知らない語は、守りの番号なら refused、ほかは failed", () => {
    for (const status of statuses) {
      for (const body of [null, "text", { result: "gone" }, { result: "unreachable" }]) {
        expect(parseChangeReply(status, body)).toBe(fallback(status));
      }
    }
  });
});

describe("Approve とマージの欄の契約", () => {
  const merging = {
    id: 1,
    phase: "done",
    items: [{ loop: "k", lane: "a", result: "partial" }],
    endedAt: 2,
  };

  it("まとめてマージの組は全部の欄が残り、知らない語は断る", () => {
    const parsed = parsePulls({ ...rawPulls("pulls"), canMerge: true, merging });
    expect(parsed.kind === "ok" ? parsed.pulls.merging : null).toEqual(merging);
    for (const path of [
      ["merging", "phase"],
      ["merging", "items", 0, "result"],
      ["pulls", 0, "blocked"],
      ["pulls", 0, "approve", "state"],
    ]) {
      const copy = { ...rawPulls("pulls"), merging: structuredClone(merging) };
      expect(parsePulls(replaced(copy, path, "mystery")).kind, path.join(".")).toBe("badShape");
    }
    expect(kindOf(changed("scene1", ["loops", 0, "approve"], "mystery"))).toBe("badShape");
  });
});

describe("形の確かめは、実行時に字からコードを作らない", () => {
  it("zod の jitless を立てる（CSP の違反を出さない）", () => {
    expect(z.config().jitless).toBe(true);
  });
});

describe("追加の指定と次の周への要求の口の返り", () => {
  const words: Readonly<Record<string, readonly number[]>> = {
    recorded: [200],
    empty: [400],
    long: [400],
    unknown: [409],
    full: [409],
    publishing: [409],
    closed: [409],
    old_runner: [409],
    no_round: [409],
    gone: [409],
    failed: [500],
    refused: [400, 403, 413, 415],
  };
  const statuses = [200, 400, 403, 409, 413, 415, 500];
  const fallback = (status: number): string => ([400, 403, 413, 415].includes(status) ? "refused" : "failed");

  it("番号と語の組が合うときだけ語を返し、ほかは守りの番号なら refused", () => {
    for (const status of statuses) {
      for (const [word, codes] of Object.entries(words)) {
        const expected = codes.includes(status) ? word : fallback(status);
        expect(parseSteerReply(status, { result: word }), `${String(status)} ${word}`).toBe(expected);
      }
      for (const body of [null, "text", { result: "mystery" }, { result: "unreachable" }]) {
        expect(parseSteerReply(status, body)).toBe(fallback(status));
      }
    }
  });

  it("保存した下書きは、形の合う物だけ残す", () => {
    const good = { title: "", change: "c", criteria: "" };
    expect(parseSteerDrafts({ good, bad: { title: "" }, worse: 1 })).toEqual({ good });
    expect(parseSteerDrafts(null)).toEqual({});
  });
});

describe("会話の口の返り", () => {
  const draft = { title: "", change: "c", criteria: ["a"] };
  const lostOf = (result: string) => ({ kind: "lost", result, why: null });

  it("形の合う 200 だけを返事にする。欠けた欄や空白だけの say は failed", () => {
    expect(parseTalkReply(200, { say: "s", draft })).toEqual({ kind: "said", say: "s", draft });
    for (const body of [
      null,
      "text",
      { say: " \n ", draft },
      { say: "s" },
      { say: "s", draft: { title: "", change: "c" } },
      { say: "s", draft: { ...draft, criteria: "a" } },
    ]) {
      expect(parseTalkReply(200, body), JSON.stringify(body)).toEqual(lostOf("failed"));
    }
    expect(parseTalkReply(202, { say: "s", draft })).toEqual(lostOf("failed"));
  });

  it("番号と語の組", () => {
    const pairs: readonly (readonly [number, unknown, string])[] = [
      [409, { result: "busy" }, "busy"],
      [504, { result: "late" }, "late"],
      [404, { result: "refused" }, "gone"],
      [404, null, "gone"],
      [400, { result: "refused" }, "refused"],
      [403, null, "refused"],
      [413, null, "refused"],
      [415, null, "refused"],
      [409, null, "failed"],
      [409, { result: "late" }, "failed"],
      [504, { result: "busy" }, "failed"],
      [500, { result: "busy" }, "failed"],
      [503, { result: "failed" }, "failed"],
    ];
    for (const [status, body, result] of pairs) {
      expect(parseTalkReply(status, body), `${String(status)} ${JSON.stringify(body)}`).toEqual(lostOf(result));
    }
  });

  it("failed には知らせの字を添え、空の知らせは添えない", () => {
    const got = parseTalkReply(502, { result: "failed", why: "上限" });
    expect(got.kind === "lost" ? got.why?.reveal() : null).toBe("上限");
    for (const why of ["", "  ", 3]) {
      expect(parseTalkReply(502, { result: "failed", why })).toEqual(lostOf("failed"));
    }
    expect(parseTalkReply(409, { result: "busy", why: "x" })).toEqual(lostOf("busy"));
  });

  it("保存した会話は、1つでも形が違えば全部捨てる", () => {
    const talk = {
      lines: [{ from: "human", text: "a" }],
      input: "",
      before: { title: "", change: "c", criteria: "" },
      mended: ["change"],
    };
    expect(parseTalks({ k: talk, j: { ...talk, before: null } })).toEqual({ k: talk, j: { ...talk, before: null } });
    for (const bad of [
      { ...talk, lines: [{ from: "you", text: "a" }] },
      { ...talk, mended: ["body"] },
      { ...talk, before: {} },
      { ...talk, input: null },
      3,
    ]) {
      expect(parseTalks({ good: talk, bad })).toEqual({});
    }
    for (const broken of [null, [1], "x"]) {
      expect(parseTalks(broken)).toEqual({});
    }
  });
});

describe("make.json の契約", () => {
  const made = (over: Readonly<Record<string, unknown>> = {}) => parseMake({ ...readyMake, ...over });

  it("できた動画の注文・違う所・決めたこと・場面を読む", () => {
    const read = made();
    expect(read.kind === "ok" ? read.make.made?.notes?.scenes?.map((scene) => scene.start_sec) : null).toEqual([
      0, 65.5,
    ]);
  });

  it("版の違いと形の違いを分け、エージェントが崩した並びと声の無い一覧は無いことにする", () => {
    expect(made({ schema: 3 }).kind).toBe("newerSchema");
    expect(made({ status: "mystery" }).kind).toBe("badShape");
    const notes = { decisions: 1, differences: null, scenes: [{}], unchecked: null };
    const read = made({ made: { ...readyMake.made, notes }, voices: { engine: "", voices: null } });
    expect(read.kind === "ok" ? [read.make.made?.notes, read.make.voices.voices] : null).toEqual([
      { decisions: null, differences: null, scenes: null, unchecked: null },
      [],
    ]);
  });
});

describe("解説動画を作る口の返り", () => {
  const voices = { engine: "E", voices: [] };

  it("番号と本文が合うときだけ受ける", () => {
    expect(parseMakeReply(202, { result: "started" })).toEqual({ kind: "started" });
    expect(parseMakeReply(200, { result: "recorded" })).toEqual({ kind: "recorded" });
    expect(parseMakeReply(200, { result: "preparing", why: "", voices })).toMatchObject({ kind: "voice" });
    expect(parseMakeReply(409, { result: "busy" })).toEqual({ kind: "refused", why: "busy" });
    expect(parseMakeReply(409, { result: "mystery" })).toEqual({ kind: "lost", result: "failed" });
    expect(parseMakeReply(500, { result: "failed" })).toEqual({ kind: "lost", result: "failed" });
    expect(parseMakeReply(403, null)).toEqual({ kind: "lost", result: "refused" });
  });

  it("足りない物と注文の誤りを持つ", () => {
    const needs = [{ name: "ffmpeg", fix: "入れる" }];
    expect(parseMakeReply(409, { result: "not_ready", needs, faults: null })).toEqual({
      kind: "notReady",
      needs,
      faults: [],
    });
    const read = parseMakeReply(409, { result: "not_ready", needs: [], faults: [{ field: "title", message: "長い" }] });
    expect(read.kind === "notReady" ? read.faults.map((fault) => fault.field) : null).toEqual(["title"]);
  });

  it("できた動画を載せる口の断りは、付ける手順の語に寄せる", () => {
    expect(parseVideoReply(409, { result: "stale" })).toEqual({ kind: "refused", why: "changed" });
    expect(parseVideoReply(409, { result: "attaching" })).toEqual({ kind: "refused", why: "busy" });
    expect(parseVideoReply(409, {})).toEqual({ kind: "lost", result: "failed" });
  });
});

describe("PR の概要の初めの文", () => {
  const summary = (body: string): string => themePullsWith({ body }).pulls[0]?.summary ?? "";

  it("見出し・図・コメントを飛ばして、初めの文だけを取る", () => {
    const body = "<!-- m -->\n## 概要\n\n```mermaid\ngraph\n```\n- **一覧**を速くする。次の文";
    expect(summary(body)).toBe("一覧を速くする。");
    expect(summary("Faster list. More.")).toBe("Faster list.");
    expect(summary("v1.2 の一覧")).toBe("v1.2 の一覧");
    expect(summary("## 見出しだけ")).toBe("");
  });
});

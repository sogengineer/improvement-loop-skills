import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { FreeText } from "@/contract/free-text";
import type { OpenDetail } from "@/domain/open-detail";
import { pullTable } from "@/domain/pulls";
import { type Item, ROUND_LANE, type Scope } from "@/domain/route";
import { itemKey, NOTHING_SENT } from "@/domain/sending";
import { type Adding, additionKey, EMPTY_DRAFT, NOTHING_ADDED, type SteerFailure, targetKey } from "@/domain/steering";
import { EMPTY_TALK, LINE_LIMIT, TALK_LIMIT, type Talk, type Talking } from "@/domain/talk";
import { doneItems } from "@/domain/views/done.view";
import { solveView } from "@/domain/views/solve.view";
import labelsSource from "@/interface/copy/ui-labels.ts?raw";
import { SolveDialog } from "@/interface/parts/SolveDialog";
import {
  appPullWith,
  boardOf,
  boardWith,
  conflictsOf,
  detailOf,
  loopOf,
  NAMES,
  NOW,
  pullsOf,
  RAW,
  rawDetail,
  rawPulls,
  rawRunningRound,
  runningRound,
  spotWith,
  themeOf,
  themePullsOf,
} from "../support/boards";
import { renderBoard, japaneseRuns as runsIn } from "../support/render-board";
import { boardHolding, conflicted, itemOf, pullsWith } from "../support/solve";

afterEach(cleanup);

const detailFor = (item: Item): OpenDetail => ({
  item,
  theme: { load: "failed", data: null },
  pulls: { load: "ok", data: themePullsOf() },
});

const boardTitle = () => themeOf(loopOf("scene2"), "awaiting_merge").title;

const PART_WORDS: readonly string[] = ["移動", "読み込み中", "からのメッセージ"];
const japaneseRuns = (root: Element): readonly string[] => runsIn(root).filter((run) => !PART_WORDS.includes(run));

describe("画面の言葉は ui-labels とデータの値だけ", () => {
  for (const name of NAMES) {
    it(`${name}: どの日本語の連なりも、言葉の表かデータの字の中にある`, () => {
      const values = JSON.stringify(RAW.get(name));
      const board = boardOf(name);
      const loops = board.loops.map((loop): Scope => ({ kind: "loop", key: loop.key }));
      const projects = board.loops.map((loop): Scope => ({ kind: "project", id: loop.project.id }));
      for (const scope of [{ kind: "all" } as const, ...projects, ...loops]) {
        const { container } = renderBoard(board, { scope, alerts: "default", now: NOW + 60_000 });
        for (const run of japaneseRuns(container)) {
          expect(labelsSource.includes(run) || values.includes(run), `「${run}」`).toBe(true);
        }
        cleanup();
      }
    });

    it(`${name}: 完了の一覧と中身も、言葉の表かデータの字だけ`, () => {
      const board = boardOf(name);
      const values = JSON.stringify([RAW.get(name), rawPulls("pulls"), rawPulls("pull")]);
      const [first] = doneItems(board, { kind: "all" });
      const opened = first === undefined ? [] : [{ item: first, detail: detailFor(first) }];
      for (const given of [{}, ...opened]) {
        const { container } = renderBoard(board, { view: "done", pulls: pullsOf(), ...given });
        const strange = japaneseRuns(container).filter((run) => !labelsSource.includes(run) && !values.includes(run));
        expect(strange).toEqual([]);
        cleanup();
      }
    });
  }
});

describe("マージの画面の言葉も ui-labels とデータの値だけ", () => {
  const board = boardOf("scene2");
  const items = doneItems(board, { kind: "all" }).map((item) => ({ ...item, result: "conflict" as const }));
  const rows = [true, false].map((intoMain, i) => ({
    key: String(i),
    target: { item: { loop: "k", lane: "a" }, pulls: [] },
    title: boardTitle(),
    prs: [
      { repo: null, number: 1 },
      { repo: null, number: 2 },
    ],
    unapproved: true,
    unchecked: true,
    intoMain,
  }));
  it("選択の欄", () => {
    const lane = themeOf(loopOf("scene2"), "awaiting_merge").lane;
    const item = { loop: loopOf("scene2").key, lane };
    const prs = themeOf(loopOf("scene2"), "awaiting_merge").prs;
    const listed = prs.map((pr) => appPullWith({ ...item, number: pr.number ?? 0, url: pr.url }));
    const { container } = renderBoard(board, {
      view: "done",
      pulls: { ...pullsOf(), pulls: listed },
      shown: { picked: [itemKey(item)] },
    });
    expect(container.querySelector(".lb-pick-bar")).not.toBeNull();
    const values = JSON.stringify(RAW.get("scene2"));
    expect(japaneseRuns(container).filter((run) => !(labelsSource.includes(run) || values.includes(run)))).toEqual([]);
  });

  const phases = ["confirming", "merging", "canceled", "done"] as const;
  for (const phase of phases) {
    it(`知らせ ${phase}・確かめの窓・設定の窓`, () => {
      const merging = { id: 1, phase, endedAt: phase === "done" ? NOW : null, items };
      for (const ask of [rows, rows.slice(0, 1)]) {
        const { container } = renderBoard(board, {
          view: "done",
          pulls: { ...pullsOf(), merging },
          shown: { ask, modesOpen: true },
        });
        const values = JSON.stringify(RAW.get("scene2")) + JSON.stringify(rawPulls("pulls"));
        expect(japaneseRuns(container).filter((run) => !(labelsSource.includes(run) || values.includes(run)))).toEqual(
          [],
        );
        cleanup();
      }
    });
  }
});

describe("データを描けないときの知らせ", () => {
  it("読み込み中は「読み込んでいます」だけを出す", () => {
    renderBoard(null, { load: "loading", lastOkAt: null });
    expect(screen.getByText("読み込んでいます")).toBeDefined();
    expect(screen.queryByRole("button", { name: "読み込み直す" })).toBeNull();
  });

  for (const load of ["newerSchema", "badShape", "failed"] as const) {
    it(`${load}: 読めない理由と、読み込み直すボタンを出す`, () => {
      let reloaded = 0;
      renderBoard(null, { load, onReload: () => (reloaded += 1) });
      expect(screen.getByText("記録を読めません")).toBeDefined();
      fireEvent.click(screen.getByRole("button", { name: "読み込み直す" }));
      expect(reloaded).toBe(1);
    });
  }

  it("読めたときは名前と周を出し、知らせは出さない", () => {
    renderBoard(boardOf("scene1"));
    expect(screen.getByText("Loop Board")).toBeDefined();
    expect(screen.getByRole("link", { name: /第1周・4件 実行中/ })).toBeDefined();
    expect(screen.queryByText("記録を読めません")).toBeNull();
  });
});

describe("解消の窓の言葉も ui-labels とデータの値だけ", () => {
  const data = conflictsOf([{ files: [spotWith("src/a.ts", { theirs: [] })], more: 1, documents: 2 }]);
  const solving = { item: itemOf(), trust: "none" as const, conflicts: { load: "ok" as const, data } };
  const view = solveView(boardHolding(), solving, {
    table: pullTable(pullsWith([conflicted()]), null),
    sending: NOTHING_SENT,
    answering: true,
    scope: { kind: "all" },
    now: NOW,
    offset: 540,
  });
  const plans = [
    "soon",
    "resume",
    "limited",
    "stopping",
    "working",
    "turn",
    "finished",
    "unreadable",
    "cleared",
  ] as const;

  it("どの様子でも、言葉の表かデータの字だけ", () => {
    if (view === null) {
      throw new Error("窓が無い");
    }
    const values = JSON.stringify(data);
    for (const plan of plans) {
      for (const [handed, after] of [[false, "ready"] as const, [true, "unapproved"] as const]) {
        const shown = { ...view, plan, handed, after, late: 12, reapprove: true };
        render(<SolveDialog view={shown} onClose={() => undefined} onTrust={() => undefined} />);
        const strange = japaneseRuns(document.body).filter(
          (run) => !labelsSource.includes(run) && !values.includes(run),
        );
        expect(strange, plan).toEqual([]);
        cleanup();
      }
    }
  });
});

describe("追加の指定の画面と取り消しの窓の言葉も ui-labels とデータの値だけ", () => {
  const board = runningRound();
  const values = JSON.stringify([rawRunningRound(), rawDetail("returned")]);
  const [loop] = board.loops;
  if (loop?.kind !== "read") {
    throw new Error("見本のループが読めない");
  }
  const lane = loop.themes.find(({ steers }) => steers === 1)?.lane ?? "";
  const theme = { loop: loop.key, lane };
  const round = { loop: loop.key, lane: ROUND_LANE };
  const failures: readonly SteerFailure[] = [
    "empty",
    "long",
    "unknown",
    "full",
    "publishing",
    "closed",
    "old_runner",
    "no_round",
    "gone",
    "failed",
    "refused",
    "unreachable",
  ];
  const addings: readonly Adding[] = [
    { kind: "sending" },
    { kind: "added" },
    ...failures.map((result): Adding => ({ kind: "failed", result })),
  ];
  const strange = (root: Element): readonly string[] =>
    japaneseRuns(root).filter((run) => !labelsSource.includes(run) && !values.includes(run));

  for (const item of [null, theme, round]) {
    it(`${item === null ? "宛先なし" : item.lane}: どの様子でも`, () => {
      const detail: OpenDetail | null = item && {
        item,
        theme: { load: "ok", data: detailOf("returned") },
        pulls: { load: "failed", data: null },
      };
      for (const adding of addings) {
        const steering = { ...NOTHING_ADDED, adds: { [targetKey(item)]: adding } };
        renderBoard(board, {
          view: "steer",
          item,
          shown: { answering: true, steering },
          ...(detail === null ? {} : { detail }),
        });
        expect(document.querySelector(".lb-steer")).not.toBeNull();
        expect(strange(document.body), JSON.stringify(adding)).toEqual([]);
        cleanup();
      }
    });
  }

  it("送れない訳・字の多すぎ・宛先なし・合言葉なし", () => {
    const long = { title: "a".repeat(121), change: "a".repeat(2001), criteria: "" };
    const steering = { ...NOTHING_ADDED, drafts: { [targetKey(theme)]: long, [targetKey(round)]: long } };
    const refused = { items: [], refused: "publishing" };
    const detail: OpenDetail = {
      item: theme,
      theme: { load: "ok", data: detailOf("returned", { steering: refused }) },
      pulls: { load: "failed", data: null },
    };
    const none = { ...board, loops: [{ ...loop, themes: [], nextRound: false }] };
    const cases = [
      renderBoard(board, { view: "steer", item: theme, detail, shown: { answering: true } }),
      renderBoard(board, { view: "steer", item: theme, shown: { answering: true, steering } }),
      renderBoard(board, { view: "steer", item: round, shown: { answering: true, steering } }),
      renderBoard(none, { view: "steer", shown: { answering: true } }),
      renderBoard(board, { view: "steer", shown: { answering: false } }),
    ];
    for (const { container } of cases) {
      expect(strange(container)).toEqual([]);
    }
  });

  const loses = ["busy", "gone", "failed", "late", "refused", "unreachable"] as const;
  const waits: readonly (Talking | null)[] = [
    null,
    { kind: "waiting" },
    ...loses.map((result): Talking => ({ kind: "lost", result, why: new FreeText("limit") })),
  ];
  const spoken = [{ from: "human", text: "a" } as const, { from: "ai", text: "b" } as const];
  const talks: readonly Talk[] = [
    { ...EMPTY_TALK, input: "a" },
    { lines: spoken, input: "a", before: EMPTY_DRAFT, mended: ["title", "change", "criteria"] },
    { ...EMPTY_TALK, lines: Array.from({ length: LINE_LIMIT / 2 }, () => spoken).flat() },
    { ...EMPTY_TALK, input: "a".repeat(TALK_LIMIT + 1) },
    { ...EMPTY_TALK, lines: spoken, input: "a".repeat(TALK_LIMIT) },
  ];
  for (const item of [null, theme, round]) {
    it(`会話（${item === null ? "宛先なし" : item.lane}）: どの様子でも`, () => {
      const key = targetKey(item);
      for (const [i, talk] of talks.entries()) {
        for (const wait of waits) {
          const talked = { talks: { [key]: talk }, waits: wait === null ? {} : { [key]: wait } };
          renderBoard(board, { view: "steer", item, shown: { answering: true, talk: talked } });
          expect(document.querySelector(".lb-talk")).not.toBeNull();
          expect(strange(document.body), `${String(i)} ${JSON.stringify(wait)}`).toEqual([]);
          cleanup();
        }
      }
    });
  }

  it("会話のできないループの、どの宛先でも", () => {
    const mute = { ...board, loops: [{ ...loop, talks: false }] };
    for (const item of [null, theme, round]) {
      renderBoard(mute, { view: "steer", item, shown: { answering: true } });
      expect(document.querySelector(".lb-steer-target")).not.toBeNull();
      expect(strange(document.body)).toEqual([]);
      cleanup();
    }
  });

  it("カードと取り消しの窓", () => {
    const [queued] = loop.queued;
    if (queued === undefined) {
      throw new Error("次の周へ回す要求が見本に無い");
    }
    const canceling = { loop: loop.key, name: queued.name, title: queued.title };
    const key = additionKey({ kind: "cancel", loop: loop.key, name: queued.name });
    for (const adding of addings) {
      renderBoard(
        { ...board, loops: [{ ...loop, nextRound: false }] },
        { shown: { answering: true, canceling, steering: { ...NOTHING_ADDED, adds: { [key]: adding } } } },
      );
      expect(strange(document.body), JSON.stringify(adding)).toEqual([]);
      cleanup();
    }
  });
});

describe("GitHub の様子が分からないカードと、終わった周の字も ui-labels とデータの値だけ", () => {
  const values = JSON.stringify([RAW.get("scene1"), RAW.get("scene6")]);
  const strange = (root: Element): readonly string[] =>
    japaneseRuns(root).filter((run) => !labelsSource.includes(run) && !values.includes(run));
  const ended = loopOf("scene6");

  it.each(["loading", "failed"] as const)("読みが %s のカード", (pullsLoad) => {
    const { container } = renderBoard(boardOf("scene1"), { pullsLoad });
    expect(container.querySelector(".lb-col-ready")).not.toBeNull();
    expect(strange(container)).toEqual([]);
  });

  it("PR が3件に足りずに終わった周", () => {
    const few = { ...ended, figures: { ...ended.figures, prs: 2 } };
    const { container } = renderBoard(boardWith(few), { scope: { kind: "loop", key: ended.key } });
    expect(strange(container)).toEqual([]);
  });
});

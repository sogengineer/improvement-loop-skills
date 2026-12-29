import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { boardSession } from "@/application/use-cases/board-session.use-case";
import { FreeText } from "@/contract/free-text";
import { parseLoopBoard, parsePulls, parseThemeDetail, parseThemePulls } from "@/contract/loop-board.schema";
import type { Board } from "@/contract/loop-board.types";
import type { OpenDetail } from "@/domain/open-detail";
import type { Item } from "@/domain/route";
import { doneItems } from "@/domain/views/done.view";
import { spokenLanguage } from "@/infrastructure/spoken-language";
import { BoardRoot } from "@/interface/app/BoardRoot";
import themePullsFeed from "../fixtures/en-open.pull.json";
import pullsFeed from "../fixtures/en-open.pulls.json";
import returned from "../fixtures/en-returned.theme.json";
import running from "../fixtures/en-running-round.board.json";
import ended from "../fixtures/en-scene6.board.json";
import {
  fakeAnswerSink,
  fakeChangeSink,
  fakeClock,
  fakeLocation,
  fakeNotifier,
  fakePrefs,
  fakeSource,
  fakeSteerSink,
  fakeTalkSink,
} from "../support/fakes";
import { type Given, japaneseRuns, renderBoard } from "../support/render-board";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const UNREADABLE = "英語の見本が形の確かめを通らない";

function boardOfEnglish(raw: unknown): Board {
  const parsed = parseLoopBoard(structuredClone(raw));
  if (parsed.kind !== "ok") {
    throw new Error(UNREADABLE);
  }
  return parsed.board;
}

const board = boardOfEnglish(running);
const finished = boardOfEnglish(ended);
const listed = parsePulls(structuredClone(pullsFeed));
const opened = parseThemePulls(structuredClone(themePullsFeed));
const themed = parseThemeDetail(structuredClone(returned));
const [loop] = board.loops;
if (listed.kind !== "ok" || opened.kind !== "ok" || themed.kind !== "ok" || loop?.kind !== "read") {
  throw new Error(UNREADABLE);
}
const { pulls } = listed;

const itemIn = (state: string): Item => {
  const found = loop.themes.find((t) => t.state === state);
  if (found === undefined) {
    throw new Error(`英語の見本に ${state} が無い`);
  }
  return { loop: loop.key, lane: found.lane };
};

const detailOf = (item: Item): OpenDetail => ({
  item,
  theme: { load: "ok", data: themed.detail },
  pulls: { load: "ok", data: opened.pulls },
});

const awaiting = itemIn("awaiting_merge");
const escalated = itemIn("escalated");
const inProgress = itemIn("running");

/** 言語の名のほかは、どの画面にも日本語が残らない。部品の locale が日本語のままでもここで落ちる */
const japaneseLeft = (): readonly string[] => japaneseRuns(document.body).filter((run) => run !== "日本語");

function shows(on: Board | null, given: Given): void {
  renderBoard(on, { ...given, shown: { language: "en", answering: true, ...given.shown } });
  expect(japaneseLeft()).toEqual([]);
}

describe("英語にした画面は、言語の名のほかに日本語が無い", () => {
  const screens: readonly (readonly [string, Given])[] = [
    ["進行中（すべて）", {}],
    ["進行中（ループ1つ）", { scope: { kind: "loop", key: loop.key } }],
    ["完了の一覧", { view: "done", pulls }],
    ["完了の中身", { view: "done", pulls, item: awaiting, detail: detailOf(awaiting) }],
    ["追加の指定", { view: "steer", item: inProgress, detail: detailOf(inProgress) }],
    ["要求の詳細（エスカレーション）", { item: escalated, detail: detailOf(escalated) }],
    ["要求の詳細（実行中）", { item: inProgress, detail: detailOf(inProgress) }],
    ["Approve の設定", { view: "done", pulls, shown: { modesOpen: true } }],
  ];

  it.each(screens)("%s", (_name, given) => {
    shows(board, given);
  });

  it("終わった周の進行中", () => {
    const [done] = finished.loops;
    shows(finished, { scope: { kind: "loop", key: done?.key ?? "" } });
  });

  it("マージの確認の窓", () => {
    const rows = doneItems(board, { kind: "all" }).map((item, i) => ({
      key: String(i),
      target: { item, pulls: [] },
      title: loop.themes[0]?.title ?? new FreeText(""),
      prs: [{ repo: null, number: 226 }],
      unapproved: true,
      unchecked: true,
      intoMain: true,
    }));
    shows(board, { view: "done", pulls, shown: { ask: rows } });
    expect(document.querySelector(".lb-ask")).not.toBeNull();
  });

  it.each(["loading", "newerSchema", "badShape", "failed"] as const)("読み込みの %s の画面", (load) => {
    shows(null, { load });
  });
});

describe("html の lang と部品の locale", () => {
  it("ブラウザが英語なら、html の lang は en で、部品の字も英語になる", async () => {
    vi.stubGlobal("navigator", { ...navigator, languages: ["en-US"] });
    const session = boardSession({
      source: fakeSource([{ kind: "ok", board }]),
      clock: { ...fakeClock(board.now), wait: () => new Promise<void>(() => undefined) },
      prefs: fakePrefs(),
      notifier: fakeNotifier("unsupported"),
      urlHash: fakeLocation(""),
      answers: fakeAnswerSink("recorded", true),
      changes: fakeChangeSink(),
      steers: fakeSteerSink(),
      talks: fakeTalkSink(),
      language: spokenLanguage(fakePrefs()),
    });
    render(<BoardRoot session={session} />);
    await screen.findByRole("navigation", { name: "Projects and loops" });
    expect(document.documentElement.lang).toBe("en");
    expect(japaneseLeft()).toEqual([]);
  });
});

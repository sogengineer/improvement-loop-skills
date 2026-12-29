import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { LanguageChoice } from "@/application/ports/language.port";
import { boardSession } from "@/application/use-cases/board-session.use-case";
import type { BoardFetch, PullsFetch } from "@/domain/poll-plan";
import { formatRoute, type Route, viewOf } from "@/domain/route";
import { spokenLanguage } from "@/infrastructure/spoken-language";
import { BoardRoot } from "@/interface/app/BoardRoot";
import { copyOf } from "@/interface/copy/ui-copy";
import { boardWith, loopOf, loopWith, NOW, pullsOf, themeOf } from "../support/boards";
import {
  fakeAnswerSink,
  fakeChangeSink,
  fakeClock,
  fakeLanguage,
  fakeLocation,
  fakeNotifier,
  fakePrefs,
  fakeSource,
  fakeSteerSink,
  fakeTalkSink,
} from "../support/fakes";
import { choiceRadios, drawerIn, liveLoop } from "../support/live-board";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const JA = copyOf("ja").UI;
const EN = copyOf("en").UI;
const board = loopOf("scene2");
const theme = themeOf(board, "asking");

/** 本物の手順で動かす画面。取りに行く口の答えだけを決める */
function open(
  fetchBoard: () => Promise<BoardFetch>,
  language: LanguageChoice = fakeLanguage(),
  view?: Route["view"],
  pulls?: PullsFetch,
) {
  const urlHash = fakeLocation(formatRoute({ scope: { kind: "all" }, item: null, ...viewOf(view) }));
  const session = boardSession({
    source: { ...fakeSource([], undefined, pulls), fetchBoard },
    clock: { ...fakeClock(NOW), wait: () => new Promise<void>(() => undefined) },
    prefs: fakePrefs(),
    notifier: fakeNotifier("unsupported"),
    urlHash,
    answers: fakeAnswerSink("recorded", true),
    changes: fakeChangeSink(),
    steers: fakeSteerSink(),
    talks: fakeTalkSink(),
    language,
  });
  return { ...render(<BoardRoot session={session} />), urlHash, user: userEvent.setup() };
}

const ok = (): Promise<BoardFetch> => Promise.resolve({ kind: "ok", board: boardWith(board) });
const english = (): HTMLElement => screen.getByRole("radio", { name: "English" });
const japanese = (): HTMLElement => screen.getByRole("radio", { name: "日本語" });

describe("画面の言語の切り替え", () => {
  it.each([
    ["進捗", undefined, undefined],
    ["マージと完了", "done", undefined],
    ["追加の指定", "steer", undefined],
    ["Approve の設定があるマージと完了", "done", { kind: "ok", pulls: pullsOf() }],
  ] as const)("%s の画面で、読み込み直さず替わって戻る", async (_, view, pulls) => {
    const run = open(ok, fakeLanguage(), view, pulls);
    await waitFor(() => expect(screen.getByRole("navigation", { name: JA.nav })).toBeDefined());
    const root = run.container.querySelector(".lb-shell");
    await run.user.click(english());
    await waitFor(() => expect(screen.getByRole("navigation", { name: EN.nav })).toBeDefined());
    expect(screen.queryByRole("navigation", { name: JA.nav })).toBeNull();
    expect(run.container.querySelector(".lb-shell")).toBe(root);
    expect(run.urlHash.reloaded()).toBe(0);
    await run.user.click(japanese());
    await waitFor(() => expect(screen.getByRole("navigation", { name: JA.nav })).toBeDefined());
  });

  it("狭い幅の上の1行は、もう一方の言語の名のボタンで、その言語の字として読ませる", async () => {
    const run = open(ok);
    const other = await screen.findByRole("button", { name: "English" });
    expect(other.getAttribute("lang")).toBe("en");
    await run.user.click(other);
    const back = await screen.findByRole("button", { name: "日本語" });
    expect(back).toBe(other);
    expect(back.getAttribute("lang")).toBe("ja");
  });

  it.each([
    ["読み込み中", (): Promise<BoardFetch> => new Promise<BoardFetch>(() => undefined), "読み込み中"],
    ["失敗", (): Promise<BoardFetch> => Promise.resolve({ kind: "failed" }), "失敗"],
  ])("%sの画面にも切り替えがある", async (_, fetchBoard) => {
    const run = open(fetchBoard);
    await run.user.click(english());
    await waitFor(() => expect(screen.getByRole("heading", { level: 1 }).textContent).toBe(EN.brand));
    expect(japanese()).toBeDefined();
  });

  it("切り替える前に始めた読みは、後から届いても使わない", async () => {
    const waiting: ((fetched: BoardFetch) => void)[] = [];
    const run = open(() => new Promise<BoardFetch>((resolve) => waiting.push(resolve)));
    await waitFor(() => expect(waiting).toHaveLength(1));
    await run.user.click(english());
    await waitFor(() => expect(waiting).toHaveLength(2));
    const named = (title: string): BoardFetch => ({
      kind: "ok",
      board: boardWith(loopWith(board, { name: title })),
    });
    waiting[0]?.(named("先に届いた日本語"));
    await new Promise((resolve) => setTimeout(resolve));
    expect(run.container.textContent).not.toContain("先に届いた日本語");
    waiting[1]?.(named("Read in English"));
    await waitFor(() => expect(run.container.textContent).toContain("Read in English"));
    expect(run.container.textContent).not.toContain("先に届いた日本語");
  });

  it("要求の詳細を開いたまま切り替えられ、開いた要求と書きかけの答えが残る", async () => {
    const run = liveLoop([board], theme.lane);
    await waitFor(() => expect(choiceRadios()).toHaveLength(2));
    await run.user.type(screen.getByRole("textbox", { name: /ひとこと/ }), "残す");
    const drawer = drawerIn(run.container);
    await run.user.click(within(drawer ?? document.body).getByRole("button", { name: "English" }));
    await waitFor(() => expect(within(drawer ?? document.body).getByRole("button", { name: EN.close })).toBeDefined());
    expect(drawerIn(run.container)).toBe(drawer);
    expect(within(drawer ?? document.body).getByRole<HTMLTextAreaElement>("textbox").value).toBe("残す");
  });

  it("確認の窓を開いたまま切り替えられる", async () => {
    const run = open(ok, fakeLanguage(), "done", { kind: "ok", pulls: pullsOf() });
    await run.user.click(await screen.findByRole("button", { name: JA.approveModes }));
    const dialog = await screen.findByRole("dialog", { name: JA.approveModes });
    await run.user.click(within(dialog).getByRole("button", { name: "English" }));
    await waitFor(() => expect(screen.getByRole("dialog", { name: EN.approveModes })).toBe(dialog));
  });

  it("確認の窓は、切り替えを持つ共通の部品だけで作る", () => {
    const sources = import.meta.glob<string>("../../src/interface/**/*.tsx", {
      eager: true,
      query: "?raw",
      import: "default",
    });
    const direct = Object.entries(sources).filter(([, code]) => code.includes("@astryxdesign/core/Dialog"));
    expect(direct.map(([path]) => path)).toEqual(["../../src/interface/parts/BoardDialog.tsx"]);
  });

  it("保存が無ければブラウザの言語で開き、選んだ言語は開き直しても同じ", async () => {
    vi.stubGlobal("navigator", { ...navigator, languages: ["fr-FR"] });
    const prefs = fakePrefs();
    const first = open(ok, spokenLanguage(prefs));
    await screen.findByRole("navigation", { name: EN.nav });
    expect(document.documentElement.lang).toBe("en");
    await first.user.click(japanese());
    await screen.findByRole("navigation", { name: JA.nav });
    expect(document.documentElement.lang).toBe("ja");
    cleanup();
    open(ok, spokenLanguage(prefs));
    expect(await screen.findByRole("navigation", { name: JA.nav })).toBeDefined();
  });
});

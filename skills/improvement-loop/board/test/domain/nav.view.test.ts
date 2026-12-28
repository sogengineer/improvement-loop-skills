import { describe, expect, it } from "vitest";
import { navView } from "@/domain/views/nav.view";
import { boardOf, boardWith, JST_OFFSET, loopOf, loopWith, runnerWith, unreadableOf } from "../support/boards";

const scene = boardOf("scene2");
const project = "おうちアプリ";
const view = navView(scene, { kind: "all" }, [], JST_OFFSET);

describe("左の一覧", () => {
  it("完了の画面では、どの行のリンクも完了の画面を保つ", () => {
    const done = navView(scene, { kind: "all" }, [], JST_OFFSET, "done");
    const hrefs = [done.all.href, ...done.projects.flatMap((p) => [p.href, ...p.loops.map((l) => l.href)])];
    expect(hrefs.filter((href) => !href.includes("view=done"))).toEqual([]);
  });

  it("すべての行は、範囲のカードの数を出す", () => {
    expect(view.all).toEqual({ href: "#", count: 10, selected: true });
  });

  it("プロジェクトもループも新しい順。読めないだけのプロジェクトは後ろ", () => {
    expect(view.projects.map((p) => p.name)).toEqual([project, "tools"]);
    const [home, tools] = view.projects;
    expect(home?.loops.map((l) => [l.key, l.repo, l.turns])).toEqual([
      ["b2c4d6e8f0a1", "ouchi-web", 1],
      ["3f9a0c1be27d", "ouchi-app", 3],
    ]);
    expect(home).toMatchObject({ turns: 4, open: true, selected: false });
    expect(tools?.loops).toMatchObject([
      { repo: null, round: null, turns: 0, status: { kind: "unreadable" }, title: { kind: "named" } },
    ]);
  });

  it("前のループは別に畳み、名が無ければ始めた時刻で呼ぶ", () => {
    const past = view.projects[0]?.past;
    expect(past?.loops.map((l) => [l.key, l.title.kind, l.status.kind])).toEqual([
      ["c1d2e3f4a5b6", "started", "finished"],
    ]);
    expect(past).toMatchObject({ turns: 0, selected: false });
  });

  it("人が閉じたプロジェクトは閉じたまま", () => {
    const closed = navView(scene, { kind: "all" }, [project], JST_OFFSET);
    expect(closed.projects.map((p) => p.open)).toEqual([false, true]);
  });

  it("選んでいる所は、プロジェクト・ループ・前のループで分かれる", () => {
    const at = navView(scene, { kind: "project", id: project }, [], JST_OFFSET);
    expect(at.all.selected).toBe(false);
    expect(at.projects[0]?.selected).toBe(true);
    const loop = navView(scene, { kind: "loop", key: "c1d2e3f4a5b6" }, [], JST_OFFSET);
    expect(loop.projects[0]).toMatchObject({ selected: false, past: { selected: true } });
    expect(loop.projects[0]?.past.loops[0]).toMatchObject({ selected: true, href: "#loop=c1d2e3f4a5b6" });
    expect(loop.projects[0]?.href).toBe(`#project=${encodeURIComponent(project)}`);
  });

  it("ループの様子は、ランナーの状態から決める", () => {
    const base = loopOf("scene1");
    const status = (loop: typeof base) =>
      navView(boardWith(loop), { kind: "all" }, [], JST_OFFSET).projects[0]?.loops[0]?.status;
    expect(status(base)).toEqual({ kind: "running", count: 4 });
    expect(status(loopWith(base, { round: { ...base.round, phase: "intake" } }))).toEqual({ kind: "intake" });
    expect(status(loopOf("scene3"))).toEqual({ kind: "limited", clock: "14:00" });
    expect(status(runnerWith(base, { state: "limited", resumeAt: null }))).toEqual({ kind: "limited", clock: null });
    for (const state of ["idle", "finished", "halted", "stopping", "stalled", "down"] as const) {
      expect(status(runnerWith(base, { state }))).toEqual({ kind: state });
    }
    const empty = navView(boardWith(unreadableOf("u", { name: null })), { kind: "all" }, [], JST_OFFSET);
    expect(empty.projects[0]?.loops[0]?.title).toEqual({ kind: "untitled" });
  });
});

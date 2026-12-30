import { describe, expect, it } from "vitest";
import { FreeText } from "@/contract/free-text";
import {
  actsForgotten,
  type Change,
  type Changes,
  changeKey,
  changeReplied,
  changeSent,
  mergeForgotten,
  modesForgotten,
  seenOf,
} from "@/domain/changes";
import { approveProjects, modeChange } from "@/domain/views/approve-modes.view";
import { type MergeAskRow, mergeOf } from "@/domain/views/merge.view";
import { boardWith, loopOf, loopWith, pullWith, unreadableOf } from "../support/boards";

const item = { loop: "k", lane: "a" };
const act: Change = { kind: "act", item, act: "approve", pulls: [] };
const merge: Change = { kind: "merge", targets: [] };
const mode: Change = { kind: "mode", repo: "example/a", approve: "optional" };
const all: readonly Change[] = [act, merge, mode];
const sent = all.reduce<Changes>(changeSent, {});
const failed = all.reduce<Changes>((changes, change) => changeReplied(changes, change, "busy"), sent);

describe("書く操作の様子", () => {
  it("見た PR は4つの欄だけを写す", () => {
    expect(seenOf([pullWith({ repo: "o/r", number: 2, base: "main", head: "h" })])).toStrictEqual([
      { repo: "o/r", number: 2, base: "main", head: "h" },
    ]);
  });

  it("鍵は、要求の操作は要求ごと、マージは1つ、Approve の要否はリポジトリごと", () => {
    expect(changeKey({ ...act, act: "draft" })).toBe(changeKey(act));
    expect(changeKey({ ...act, item: { loop: "k", lane: "b" } })).not.toBe(changeKey(act));
    expect(changeKey({ kind: "merge", targets: [{ item, pulls: [] }] })).toBe(changeKey(merge));
    expect(changeKey({ ...mode, repo: "example/b" })).not.toBe(changeKey(mode));
    expect(new Set(all.map(changeKey)).size).toBe(3);
  });

  it("通れば消し、通らなければ理由を残す", () => {
    expect(sent[changeKey(act)]).toEqual({ kind: "sending", act: "approve" });
    expect(sent[changeKey(merge)]).toEqual({ kind: "sending", act: null });
    expect(failed[changeKey(mode)]).toEqual({ kind: "failed", act: null, result: "busy" });
    expect(changeReplied(sent, act, "recorded")[changeKey(act)]).toBeUndefined();
    expect(changeReplied(sent, merge, "started")[changeKey(merge)]).toBeUndefined();
  });

  it("忘れるのはその相手の失敗だけで、送っている物は残す", () => {
    for (const [forget, change] of [
      [(changes: Changes) => actsForgotten(changes, item), act],
      [mergeForgotten, merge],
      [modesForgotten, mode],
    ] as const) {
      expect(Object.keys(forget(sent))).toHaveLength(3);
      expect(Object.keys(forget(failed)).sort((a, b) => a.localeCompare(b))).toEqual(
        all
          .filter((other) => other !== change)
          .map(changeKey)
          .sort((a, b) => a.localeCompare(b)),
      );
    }
  });
});

describe("まとめてマージで送る中身", () => {
  it("確かめた行の要求を、見た先頭のまま全部送る", () => {
    const targets = ["a", "b"].map((lane) => ({
      item: { loop: "k", lane },
      pulls: [{ repo: "o/r", number: 1, base: "main", head: `見た ${lane}` }],
    }));
    const rows = targets.map(
      (target): MergeAskRow => ({
        key: target.item.lane,
        target,
        title: new FreeText("題"),
        prs: [],
        unapproved: false,
        unchecked: false,
        intoMain: true,
      }),
    );
    expect(mergeOf(rows)).toEqual({ kind: "merge", targets });
  });
});

describe("Approve の要否の窓の中身", () => {
  const base = loopOf("scene1");
  const loop = (key: string, startedAt: number, project: string, repo: string, approve: "required" | "optional") =>
    loopWith(base, {
      key,
      startedAt,
      approve,
      project: { id: project, name: `${project}の名` },
      repo: { id: repo, name: repo },
    });

  it("左の一覧と同じ順で、同じリポジトリは最初の1か所だけ。GitHub に無い物と、空になるプロジェクトは出さない", () => {
    const board = boardWith(
      loop("1", 1, "p", "o/old", "required"),
      loop("2", 4, "p", "o/new", "optional"),
      loop("3", 3, "q", "o/new", "optional"),
      loop("4", 2, "q", "o/q", "required"),
      loop("5", 5, "local", "local:x", "required"),
      unreadableOf("6", { project: { id: "u", name: "u の名" }, repo: { id: "o/u", name: "u" }, approve: "optional" }),
    );
    const found = approveProjects(board, {});
    expect(found.map((p) => [p.id, p.name, p.repos.map((r) => [r.id, r.mode])])).toEqual([
      [
        "p",
        "pの名",
        [
          ["o/new", "optional"],
          ["o/old", "required"],
        ],
      ],
      ["q", "qの名", [["o/q", "required"]]],
      ["u", "u の名", [["o/u", "optional"]]],
    ]);
  });

  it("選んだ値を、その行のリポジトリへ送る", () => {
    const [row] = approveProjects(boardWith(loop("1", 1, "p", "o/r", "required")), {})[0]?.repos ?? [];
    const sentFor = (value: string) => row && modeChange(row, value);
    expect(sentFor("optional")).toEqual({ kind: "mode", repo: "o/r", approve: "optional" });
    expect(sentFor("required")).toEqual({ kind: "mode", repo: "o/r", approve: "required" });
  });

  it("送っている行と、送れなかった行の理由を持つ", () => {
    const board = boardWith(loop("1", 1, "p", "example/a", "required"));
    const row = (changes: Changes) => approveProjects(board, changes)[0]?.repos[0];
    expect(row({})).toMatchObject({ sending: false, failed: null });
    expect(row(changeSent({}, mode))).toMatchObject({ sending: true, failed: null });
    expect(row(changeReplied({}, mode, "failed"))).toMatchObject({ sending: false, failed: "failed" });
  });
});

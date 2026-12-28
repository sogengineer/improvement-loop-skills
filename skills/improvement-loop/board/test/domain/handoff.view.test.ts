import fc from "fast-check";
import { describe, expect, it } from "vitest";
import type { Handoff, ThemeDetail, Visit } from "@/contract/loop-board.types";
import { type HandoffContext, handoffView } from "@/domain/views/handoff.view";
import { detailOf, loopOf } from "../support/boards";

const returned = detailOf("returned");
const asked = detailOf("asking");
const names = new Map(loopOf("scene2").steps.map((s) => [s.id, s.name]));
const href = (at: number): string => `#at=${String(at)}`;
const ctx: HandoffContext = { names, note: { kind: "none" }, started: false, href };
const view = (detail: ThemeDetail, at: number, over: Partial<HandoffContext> = {}) => {
  const found = handoffView(detail, at, { ...ctx, ...over });
  if (found === null) {
    throw new Error("受け渡しが無い");
  }
  return found;
};
const nameOf = (step: Visit["step"]): string => String(names.get(step));

/** 1つの駅の受け渡しだけを差し替える */
const patched = (detail: ThemeDetail, at: number, over: Partial<Handoff>): ThemeDetail => ({
  ...detail,
  handoffs: detail.handoffs.map((h, i) => (i === at ? { ...h, ...over } : h)),
});

describe("受け渡しの見せる形", () => {
  it("受け渡しの無い番号は何も返さない", () => {
    expect(handoffView(asked, 4, ctx)).toBeNull();
    expect(handoffView(asked, -1, ctx)).toBeNull();
    expect(handoffView({ ...asked, path: [] }, 0, ctx)).toBeNull();
  });

  it("2回以上通るステップだけ、回の数を持つ", () => {
    expect(view(returned, 0).stop).toEqual({ name: nameOf("design"), lap: null });
    expect(view(returned, 3).stop).toEqual({ name: nameOf("implement"), lap: 2 });
  });

  it("受け取った物の相手は、駅の呼び方と href になる。受け付けは種類だけ", () => {
    expect(view(returned, 0).received[0]?.from).toEqual({ kind: "intake" });
    expect(view(returned, 3).received[0]?.from).toEqual({
      kind: "step",
      stop: { name: nameOf("check"), lap: 1, href: "#at=2" },
    });
    expect(view(returned, 0).sent[0]?.from).toBeNull();
  });

  it("番号の無いステップの相手は、相手なしにする", () => {
    const [group] = asked.handoffs[1]?.received ?? [];
    if (group === undefined) {
      throw new Error("受け取った物が無い");
    }
    const lost = patched(asked, 1, { received: [{ ...group, from: { kind: "step", at: null } }] });
    expect(view(lost, 1).received[0]?.from).toBeNull();
  });

  it("渡した先は、問いなら利用者、通れば次の駅で、打ち切り・途中・最後には無い", () => {
    expect(view(asked, 3).to).toEqual({ kind: "you" });
    expect(view(asked, 2).to).toMatchObject({ kind: "step", stop: { href: "#at=3" } });
    expect(view(patched(asked, 3, { end: "pass" }), 3).to).toMatchObject({ kind: "step", stop: { href: null } });
    for (const end of ["abandon", null] as const) {
      expect(view(patched(asked, 2, { end }), 2).to).toBeNull();
    }
    expect(view(returned, 10).to).toBeNull();
  });

  it("前と次の href は、移れる駅があるときだけ持つ", () => {
    expect(view(asked, 0)).toMatchObject({ prev: null, next: "#at=1" });
    expect(view(asked, 3)).toMatchObject({ prev: "#at=2", next: null });
  });

  it("終わった駅は done、終わりの無い今の駅は、実行中か・1度は起こしたかで分ける", () => {
    expect(view(asked, 0, { started: true }).did.phase).toBe("done");
    expect(view(asked, 3).did.phase).toBe("done");
    const open = patched(asked, 3, { end: null });
    expect(view(open, 3, { started: true }).did.phase).toBe("running");
    expect(view(open, 3).did.phase).toBe("stopped");
    expect(view(patched(open, 3, { received: [] }), 3).did.phase).toBe("idle");
  });

  it("したことと、誰がは、記録の値のまま持つ", () => {
    const found = view(returned, 3, { note: { kind: "took", minutes: 6 } });
    expect(found.note).toEqual({ kind: "took", minutes: 6 });
    expect(found.who).toBe(returned.handoffs[3]?.who);
    expect(found.did).toMatchObject({ step: "implement", count: 1, end: "pass", again: [] });
    expect(found.did.commits).toBe(returned.handoffs[3]?.did.commits);
  });
});

describe("受け渡しの性質", () => {
  const [sample] = returned.handoffs;
  const visit = fc.constantFrom("design", "implement", "check", "review", "accept", "publish");
  const paths = fc.tuple(fc.array(visit, { maxLength: 8 }), fc.array(visit, { minLength: 1, maxLength: 4 }));

  it("次をたどると通った駅を1度ずつ通り、前をたどると逆に戻る", () => {
    fc.assert(
      fc.property(paths, ([ahead, walked]) => {
        const stop = { lap: 1, minutes: null, at: null };
        const detail: ThemeDetail = {
          ...returned,
          path: [
            ...walked.map((step): Visit => ({ ...stop, step, state: "done" })),
            ...ahead.map((step): Visit => ({ ...stop, step, state: "ahead" })),
          ],
          handoffs: walked.flatMap(() => (sample === undefined ? [] : [sample])),
        };
        const follow = (at: number, to: "prev" | "next"): readonly number[] => {
          const link = view(detail, at)[to];
          return link === null ? [at] : [at, ...follow(Number(link.slice("#at=".length)), to)];
        };
        const all = walked.map((_, i) => i);
        expect(follow(0, "next")).toEqual(all);
        expect(follow(walked.length - 1, "prev")).toEqual(all.toReversed());
      }),
    );
  });
});

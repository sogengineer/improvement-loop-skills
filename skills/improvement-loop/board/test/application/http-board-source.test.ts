import { afterEach, describe, expect, it, vi } from "vitest";
import type { Change } from "@/domain/changes";
import type { SendRequest } from "@/domain/sending";
import type { Addition } from "@/domain/steering";
import {
  httpAnswerSink,
  httpBoardSource,
  httpChangeSink,
  httpSteerSink,
  httpTalkSink,
  openOutside,
} from "@/infrastructure/http-board-source";
import readyMake from "../fixtures/ready.make.json";
import { RAW, rawConflicts, rawDetail, rawPulls } from "../support/boards";

type Call = { readonly url: string; readonly init: RequestInit };

const respond = (status: number, body: unknown = null): Response => new Response(JSON.stringify(body), { status });

function stubFetch(reply: () => Promise<Response>): Call[] {
  const calls: Call[] = [];
  vi.stubGlobal("fetch", (url: string, init: RequestInit) => {
    calls.push({ url, init });
    return reply();
  });
  return calls;
}

const stubToken = (token: string | null): void => {
  vi.stubGlobal("document", { querySelector: () => (token === null ? null : { getAttribute: () => token }) });
};

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("board.json を取る口", () => {
  it("いつも全部のループを1本で取る", async () => {
    const calls = stubFetch(() => Promise.resolve(respond(200, RAW.get("scene2"))));
    expect((await httpBoardSource.fetchBoard()).kind).toBe("ok");
    expect(calls.map((c) => c.url)).toEqual(["board.json"]);
  });

  it("200 のほかと通信の失敗は、失敗にする", async () => {
    for (const status of [404, 422, 500]) {
      stubFetch(() => Promise.resolve(respond(status)));
      expect((await httpBoardSource.fetchBoard()).kind).toBe("failed");
    }
    stubFetch(() => Promise.reject(new Error("x")));
    expect((await httpBoardSource.fetchBoard()).kind).toBe("failed");
  });
});

describe("theme.json を取る口", () => {
  const item = { loop: "a b", lane: "r1/a" };

  it("開いた要求のループとレーンを付けて、キャッシュを使わずに取る", async () => {
    const calls = stubFetch(() => Promise.resolve(respond(200, rawDetail("asking"))));
    expect((await httpBoardSource.fetchTheme(item)).kind).toBe("ok");
    expect(calls.map((c) => c.url)).toEqual(["theme.json?loop=a%20b&lane=r1%2Fa"]);
    expect(calls[0]?.init.cache).toBe("no-store");
  });

  it("200 のほかと通信の失敗は、失敗にする", async () => {
    for (const status of [404, 503]) {
      stubFetch(() => Promise.resolve(respond(status)));
      expect((await httpBoardSource.fetchTheme(item)).kind).toBe("failed");
    }
    stubFetch(() => Promise.reject(new Error("x")));
    expect((await httpBoardSource.fetchTheme(item)).kind).toBe("failed");
  });
});

describe("PR の様子を取る口", () => {
  const item = { loop: "a b", lane: "r1/a" };
  const sources = [
    ["pulls", () => httpBoardSource.fetchPulls(), "pulls.json"],
    ["pull", () => httpBoardSource.fetchThemePulls(item), "pull.json?loop=a%20b&lane=r1%2Fa"],
  ] as const;

  it("キャッシュを使わずに取る", async () => {
    for (const [name, take, url] of sources) {
      const calls = stubFetch(() => Promise.resolve(respond(200, rawPulls(name))));
      expect((await take()).kind).toBe("ok");
      expect(calls.map((c) => c.url)).toEqual([url]);
      expect(calls[0]?.init.cache).toBe("no-store");
    }
  });

  it("ぶつかった所は、ループとレーンを付けてキャッシュを使わずに取り、30秒まで待つ", async () => {
    const timeout = vi.spyOn(AbortSignal, "timeout");
    const calls = stubFetch(() => Promise.resolve(respond(200, rawConflicts())));
    expect((await httpBoardSource.fetchConflicts(item)).kind).toBe("ok");
    expect(calls.map((c) => c.url)).toEqual(["conflict.json?loop=a%20b&lane=r1%2Fa"]);
    expect(calls[0]?.init.cache).toBe("no-store");
    expect(timeout.mock.calls).toEqual([[30_000]]);
    timeout.mockRestore();
    stubFetch(() => Promise.resolve(respond(503)));
    expect((await httpBoardSource.fetchConflicts(item)).kind).toBe("failed");
  });

  it("PR の一覧と中身は30秒まで待ち、ほかは12秒で諦める", async () => {
    const timeout = vi.spyOn(AbortSignal, "timeout");
    stubFetch(() => Promise.resolve(respond(503)));
    await httpBoardSource.fetchPulls();
    await httpBoardSource.fetchThemePulls(item);
    await httpBoardSource.fetchTheme(item);
    await httpBoardSource.fetchBoard();
    expect(timeout.mock.calls).toEqual([[30_000], [30_000], [12_000], [12_000]]);
    timeout.mockRestore();
  });

  it("200 のほかと通信の失敗は失敗にし、形違いは分ける", async () => {
    for (const [, take] of sources) {
      for (const status of [404, 503]) {
        stubFetch(() => Promise.resolve(respond(status)));
        expect((await take()).kind).toBe("failed");
      }
      stubFetch(() => Promise.reject(new Error("x")));
      expect((await take()).kind).toBe("failed");
      stubFetch(() => Promise.resolve(respond(200, {})));
      expect((await take()).kind).toBe("badShape");
    }
  });
});

describe("送る口", () => {
  const requests: readonly (readonly [SendRequest, string, object])[] = [
    [
      { kind: "answer", lane: "r1/a", at: 5, question: "q1", choice: "c", text: "t" },
      "answer?loop=1",
      { lane: "r1/a", at: 5, question: "q1", choice: "c", text: "t" },
    ],
    [
      { kind: "instruct", instruction: "retry", lane: "r1/a", at: 5 },
      "instruct?loop=1",
      { instruction: "retry", lane: "r1/a", at: 5 },
    ],
    [
      { kind: "instruct", instruction: "abandon", lane: "r1/a", at: 5 },
      "instruct?loop=1",
      { instruction: "abandon", lane: "r1/a", at: 5 },
    ],
    [{ kind: "instruct", instruction: "halt", lane: "" }, "instruct?loop=1", { instruction: "halt", lane: "" }],
    [{ kind: "restart" }, "restart?loop=1", {}],
  ];

  it("合言葉を頭に付け、受ける中身だけを送る", async () => {
    stubToken("secret");
    for (const [request, url, body] of requests) {
      const calls = stubFetch(() => Promise.resolve(respond(200, { result: "recorded" })));
      await expect(httpAnswerSink.send("1", request)).resolves.toBe("recorded");
      expect(calls[0]?.url).toBe(url);
      await expect(new Response(calls[0]?.init.body).json()).resolves.toStrictEqual(body);
      expect(new Headers(calls[0]?.init.headers).get("X-Loop-Board-Token")).toBe("secret");
    }
    expect(httpAnswerSink.enabled()).toBe(true);
  });

  it("合言葉の無い画面は送らない", async () => {
    stubToken(null);
    const calls = stubFetch(() => Promise.resolve(respond(200)));
    expect(httpAnswerSink.enabled()).toBe(false);
    await expect(httpAnswerSink.send("1", { kind: "restart" })).resolves.toBe("refused");
    expect(calls).toEqual([]);
  });

  it("本文の無い返りと通信の失敗", async () => {
    stubToken("secret");
    stubFetch(() => Promise.resolve(new Response("x", { status: 403 })));
    await expect(httpAnswerSink.send("1", { kind: "restart" })).resolves.toBe("refused");
    stubFetch(() => Promise.reject(new Error("x")));
    await expect(httpAnswerSink.send("1", { kind: "restart" })).resolves.toBe("unreachable");
  });
});

describe("外のブラウザで開く口", () => {
  const url = "https://example.com/pull/1?a=b&c=%20";

  it("合言葉の頭と JSON で URL だけを送り、時間切れを付ける", async () => {
    stubToken("secret");
    const timeout = vi.spyOn(AbortSignal, "timeout");
    const calls = stubFetch(() => Promise.resolve(respond(200, { result: "recorded" })));
    await openOutside(url);
    expect(calls.map((c) => c.url)).toEqual(["open"]);
    expect(calls[0]?.init.method).toBe("POST");
    expect(calls[0]?.init.cache).toBe("no-store");
    const headers = new Headers(calls[0]?.init.headers);
    expect(headers.get("Content-Type")).toBe("application/json");
    expect(headers.get("X-Loop-Board-Token")).toBe("secret");
    await expect(new Response(calls[0]?.init.body).json()).resolves.toStrictEqual({ url });
    expect(timeout).toHaveBeenCalledWith(30000);
    expect(calls[0]?.init.signal).toBe(timeout.mock.results[0]?.value);
    timeout.mockRestore();
  });

  it("合言葉が無ければ送らずに拒否する", async () => {
    stubToken(null);
    const calls = stubFetch(() => Promise.resolve(respond(200)));
    await expect(openOutside(url)).rejects.toThrow("no token");
    expect(calls).toEqual([]);
  });

  it("断られた返りと応答なしは拒否にする", async () => {
    stubToken("secret");
    for (const status of [400, 403, 500]) {
      stubFetch(() => Promise.resolve(respond(status)));
      await expect(openOutside(url)).rejects.toThrow(String(status));
    }
    stubFetch(() => Promise.reject(new DOMException("x", "TimeoutError")));
    await expect(openOutside(url)).rejects.toThrow("x");
  });
});

describe("PR へ書く口", () => {
  const pulls = [{ repo: "o/r", number: 2, base: "main", head: "h" }];
  const item = { loop: "a b", lane: "r1/a" };
  const changes: readonly (readonly [Change, string, object])[] = [
    [{ kind: "act", item, act: "approve", pulls }, "pull?loop=a%20b", { lane: "r1/a", act: "approve", pulls }],
    [{ kind: "merge", targets: [{ item, pulls }] }, "merge", { items: [{ loop: "a b", lane: "r1/a", pulls }] }],
    [{ kind: "mode", repo: "o/r", approve: "optional" }, "settings", { repo: "o/r", approve: "optional" }],
  ];

  it("操作ごとの宛先へ、受ける中身だけを合言葉の頭を付けて送り、90秒まで待つ", async () => {
    stubToken("secret");
    const timeout = vi.spyOn(AbortSignal, "timeout");
    for (const [change, url, body] of changes) {
      const calls = stubFetch(() => Promise.resolve(respond(200, { result: "recorded" })));
      await expect(httpChangeSink.send(change)).resolves.toBe("recorded");
      expect(calls.map((c) => c.url)).toEqual([url]);
      expect(calls[0]?.init.method).toBe("POST");
      expect(calls[0]?.init.cache).toBe("no-store");
      await expect(new Response(calls[0]?.init.body).json()).resolves.toStrictEqual(body);
      expect(new Headers(calls[0]?.init.headers).get("X-Loop-Board-Token")).toBe("secret");
      expect(timeout).toHaveBeenLastCalledWith(90_000);
      expect(calls[0]?.init.signal).toBe(timeout.mock.results.at(-1)?.value);
    }
    timeout.mockRestore();
  });

  it("返りの番号と語の組を契約で読み、時間切れと通信の失敗は unreachable、合言葉が無ければ送らない", async () => {
    stubToken("secret");
    const change: Change = { kind: "merge", targets: [] };
    for (const [status, result] of [
      [202, "started"],
      [409, "moved"],
      [500, "failed"],
    ] as const) {
      stubFetch(() => Promise.resolve(respond(status, { result })));
      await expect(httpChangeSink.send(change)).resolves.toBe(result);
    }
    stubFetch(() => Promise.resolve(new Response("x", { status: 403 })));
    await expect(httpChangeSink.send(change)).resolves.toBe("refused");
    stubFetch(() => Promise.reject(new DOMException("x", "TimeoutError")));
    await expect(httpChangeSink.send(change)).resolves.toBe("unreachable");
    stubToken(null);
    const calls = stubFetch(() => Promise.resolve(respond(200)));
    await expect(httpChangeSink.send(change)).resolves.toBe("refused");
    expect(calls).toEqual([]);
  });
});

describe("追加の指定と次の周への要求の口", () => {
  const additions: readonly (readonly [Addition, string, object])[] = [
    [
      { kind: "steer", item: { loop: "a b", lane: "r1/a" }, text: "t" },
      "steer?loop=a%20b",
      { lane: "r1/a", text: "t" },
    ],
    [{ kind: "request", loop: "a b", title: "題", body: "b" }, "request?loop=a%20b", { title: "題", body: "b" }],
    [{ kind: "cancel", loop: "a b", name: "n.md" }, "request?loop=a%20b", { cancel: "n.md" }],
  ];
  const cancel: Addition = { kind: "cancel", loop: "1", name: "n.md" };

  it("操作ごとの宛先へ、受ける中身だけを合言葉の頭を付けて送り、30秒まで待つ", async () => {
    stubToken("secret");
    const timeout = vi.spyOn(AbortSignal, "timeout");
    for (const [addition, url, body] of additions) {
      const calls = stubFetch(() => Promise.resolve(respond(200, { result: "recorded" })));
      await expect(httpSteerSink.add(addition)).resolves.toBe("recorded");
      expect(calls.map((c) => c.url)).toEqual([url]);
      expect(calls[0]?.init.method).toBe("POST");
      expect(calls[0]?.init.cache).toBe("no-store");
      await expect(new Response(calls[0]?.init.body).json()).resolves.toStrictEqual(body);
      expect(new Headers(calls[0]?.init.headers).get("X-Loop-Board-Token")).toBe("secret");
      expect(timeout).toHaveBeenLastCalledWith(30_000);
      expect(calls[0]?.init.signal).toBe(timeout.mock.results.at(-1)?.value);
    }
    timeout.mockRestore();
  });

  it("返りを契約で読み、応答が無いか、通った返りが途中で切れたら unreachable、合言葉が無ければ送らない", async () => {
    stubToken("secret");
    stubFetch(() => Promise.resolve(respond(409, { result: "gone" })));
    await expect(httpSteerSink.add(cancel)).resolves.toBe("gone");
    stubFetch(() => Promise.resolve(new Response("x", { status: 415 })));
    await expect(httpSteerSink.add(cancel)).resolves.toBe("refused");
    stubFetch(() => Promise.reject(new DOMException("x", "TimeoutError")));
    await expect(httpSteerSink.add(cancel)).resolves.toBe("unreachable");
    stubFetch(() => Promise.resolve(new Response('{"result":"reco', { status: 200 })));
    await expect(httpSteerSink.add(cancel)).resolves.toBe("unreachable");
    stubFetch(() => Promise.resolve(new Response('{"result":"go', { status: 409 })));
    await expect(httpSteerSink.add(cancel)).resolves.toBe("failed");
    stubToken(null);
    const calls = stubFetch(() => Promise.resolve(respond(200)));
    await expect(httpSteerSink.add(cancel)).resolves.toBe("refused");
    expect(calls).toEqual([]);
  });
});

describe("会話の口", () => {
  const draft = { title: "", change: " 変化 ", criteria: "- 一つ\n\n・二つ " };
  const talk = [
    { from: "ai", text: "a" },
    { from: "human", text: "h" },
  ] as const;
  const ask = (lane: string) => ({ item: { loop: "a b", lane }, talk, draft });
  const sent = { title: "", change: " 変化 ", criteria: ["一つ", "二つ"] };
  const reply = { say: "s", draft: { title: "", change: "c", criteria: [] } };

  it("本文は配る側が受ける形のままで、次の周の lane は null。合言葉を付けて190秒まで待つ", async () => {
    stubToken("secret");
    const timeout = vi.spyOn(AbortSignal, "timeout");
    for (const [lane, expected] of [
      ["r1/a", "r1/a"],
      ["round", null],
    ] as const) {
      const calls = stubFetch(() => Promise.resolve(respond(200, reply)));
      await expect(httpTalkSink.talk(ask(lane)).reply).resolves.toEqual({ kind: "said", ...reply });
      expect(calls.map((c) => c.url)).toEqual(["talk?loop=a%20b"]);
      expect(calls[0]?.init.method).toBe("POST");
      expect(calls[0]?.init.cache).toBe("no-store");
      const body = await new Response(calls[0]?.init.body).text();
      expect(body).toBe(JSON.stringify({ lane: expected, talk, draft: sent }));
      expect(new Headers(calls[0]?.init.headers).get("X-Loop-Board-Token")).toBe("secret");
      expect(timeout).toHaveBeenLastCalledWith(190_000);
      expect(calls[0]?.init.signal?.aborted).toBe(false);
    }
    timeout.mockRestore();
  });

  it("止めると fetch の合図が切れ、時間切れでも切れる", async () => {
    stubToken("secret");
    const limit = new AbortController();
    const timeout = vi.spyOn(AbortSignal, "timeout").mockReturnValue(limit.signal);
    for (const cut of ["stop", "timeout"]) {
      const calls = stubFetch(() => Promise.resolve(respond(200, reply)));
      const call = httpTalkSink.talk(ask("r1/a"));
      if (cut === "stop") {
        call.stop();
      } else {
        limit.abort();
      }
      expect(calls[0]?.init.signal?.aborted).toBe(true);
      await call.reply;
    }
    timeout.mockRestore();
  });

  it("応答が無いか途中で切れたら unreachable、合言葉が無ければ送らず refused", async () => {
    stubToken("secret");
    const lost = (result: string) => ({ kind: "lost", result, why: null });
    stubFetch(() => Promise.reject(new DOMException("x", "AbortError")));
    await expect(httpTalkSink.talk(ask("r1/a")).reply).resolves.toEqual(lost("unreachable"));
    stubFetch(() => Promise.resolve(new Response('{"say":"', { status: 200 })));
    await expect(httpTalkSink.talk(ask("r1/a")).reply).resolves.toEqual(lost("unreachable"));
    stubFetch(() => Promise.resolve(new Response("x", { status: 404 })));
    await expect(httpTalkSink.talk(ask("r1/a")).reply).resolves.toEqual(lost("gone"));
    stubToken(null);
    const calls = stubFetch(() => Promise.resolve(respond(200, reply)));
    await expect(httpTalkSink.talk(ask("r1/a")).reply).resolves.toEqual(lost("refused"));
    expect(calls).toEqual([]);
  });
});

describe("解説動画の口", () => {
  const item = { loop: "a b", lane: "r1/a" };

  it("様子は、ループとレーンを付けて取る", async () => {
    const calls = stubFetch(() => Promise.resolve(respond(200, { schema: 2, jobs: [] })));
    expect(await httpBoardSource.fetchVideoJobs(item)).toEqual({ kind: "ok", jobs: [] });
    expect(calls.map((c) => c.url)).toEqual(["video.json?loop=a%20b&lane=r1%2Fa"]);
  });

  it("送る本文は、レーン・操作・番号・写しの番号だけで、ファイルの場所も画面の字も送らない", async () => {
    stubToken("t");
    const calls = stubFetch(() => Promise.resolve(respond(202, { result: "started" })));
    const asks = [
      { act: "choose", item, number: 4, repo: "o/r", replacing: true },
      { act: "attach", item, number: 4, pick: "ab" },
      { act: "remove", item, number: 4, seen: "s" },
      { act: "cancel", item, number: 4, pick: "ab" },
    ] as const;
    for (const ask of asks) {
      expect(await httpChangeSink.video(ask)).toEqual({ kind: "started" });
    }
    expect(calls.map((c) => c.url)).toEqual(Array<string>(4).fill("video?loop=a%20b"));
    expect(calls.map((c): unknown => JSON.parse(typeof c.init.body === "string" ? c.init.body : ""))).toEqual(
      [
        ["choose", ""],
        ["attach", "ab"],
        ["remove", ""],
        ["cancel", "ab"],
      ].map(([act, pick]) => ({ lane: "r1/a", act, number: 4, pick, ...(act === "remove" ? { seen: "s" } : {}) })),
    );
  });

  it("合言葉が無ければ断り、応答が無ければ届かないとする", async () => {
    const ask = { act: "remove", item, number: 4, seen: "s" } as const;
    stubToken(null);
    expect(await httpChangeSink.video(ask)).toEqual({ kind: "lost", result: "refused" });
    stubToken("t");
    stubFetch(() => Promise.reject(new Error("x")));
    expect(await httpChangeSink.video(ask)).toEqual({ kind: "lost", result: "unreachable" });
  });
});

const bodyOf = (calls: readonly Call[]): unknown => {
  const body = calls[0]?.init.body;
  return typeof body === "string" ? JSON.parse(body) : null;
};

describe("解説動画を作る口", () => {
  const item = { loop: "a b", lane: "r1/a" };
  const sent = async (ask: Parameters<typeof httpChangeSink.make>[0]): Promise<unknown[]> => {
    stubToken("t");
    const calls = stubFetch(() => Promise.resolve(respond(202, { result: "started" })));
    await httpChangeSink.make(ask);
    return [calls[0]?.url, bodyOf(calls)];
  };

  it("様子をキャッシュを使わずに取る", async () => {
    const calls = stubFetch(() => Promise.resolve(respond(200, readyMake)));
    expect((await httpBoardSource.fetchMake()).kind).toBe("ok");
    expect(calls.map((c) => c.url)).toEqual(["make.json"]);
  });

  it("受ける欄だけを送る。やめるは番号だけで、続けて付ける操作は送らない", async () => {
    const follow = { act: "chooseMade", item, number: 1, repo: "o/r", replacing: false, id: "m" } as const;
    expect(await sent({ act: "stop", item, id: "n", follow })).toEqual(["make?loop=a%20b", { act: "stop", id: "n" }]);
    expect(await sent({ act: "sample", item, speaker: "3", speed: 1 })).toEqual([
      "make?loop=a%20b",
      { lane: "r1/a", act: "sample", speaker: "3", speed: 1 },
    ]);
  });

  it("できた動画を載せる操作は、番号を付けて付ける口へ送る", async () => {
    stubToken("t");
    const calls = stubFetch(() => Promise.resolve(respond(409, { result: "stale" })));
    await httpChangeSink.video({ act: "chooseMade", item, number: 1, repo: "o/r", replacing: false, id: "m" });
    expect(bodyOf(calls)).toEqual({
      lane: "r1/a",
      act: "choose-made",
      number: 1,
      pick: "",
      id: "m",
    });
  });

  it("合言葉が無ければ送らずに断りにする", async () => {
    stubToken(null);
    expect(await httpChangeSink.make({ act: "voices", item })).toEqual({ kind: "lost", result: "refused" });
  });
});

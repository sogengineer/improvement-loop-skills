import { afterEach, describe, expect, it, vi } from "vitest";
import { localPrefs } from "@/infrastructure/local-prefs";

function stubStorage(initial: string | null) {
  let value = initial;
  vi.stubGlobal("localStorage", {
    getItem: () => value,
    setItem: (_: string, next: string) => {
      value = next;
    },
  });
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("知らせた番の控え", () => {
  it("ループごとに残して読み戻す", () => {
    stubStorage(null);
    localPrefs.writeAlerted("1", ["a"]);
    localPrefs.writeAlerted("2", ["b"]);
    expect(localPrefs.readAlerted("1")).toEqual(["a"]);
    expect(localPrefs.readAlerted("2")).toEqual(["b"]);
  });

  it("壊れた控えと使えない保存は空にする", () => {
    for (const broken of ["[1]", "null", "{", '{"1":[2]}']) {
      stubStorage(broken);
      expect(localPrefs.readAlerted("1")).toEqual([]);
    }
    vi.stubGlobal("localStorage", undefined);
    expect(localPrefs.readAlerted("1")).toEqual([]);
    expect(() => {
      localPrefs.writeAlerted("1", ["a"]);
    }).not.toThrow();
  });
});

describe("書きかけの答え", () => {
  const stubSession = (initial: string | null) => {
    let value = initial;
    vi.stubGlobal("sessionStorage", {
      getItem: () => value,
      setItem: (_: string, next: string) => {
        value = next;
      },
    });
  };
  const draft = { choice: "a", text: "字" };

  it("そのタブの保存に残して読み戻す", () => {
    stubSession(null);
    expect(localPrefs.readDrafts()).toEqual({});
    localPrefs.writeDrafts({ k: draft });
    expect(localPrefs.readDrafts()).toEqual({ k: draft });
  });

  it("形の合わない値は捨て、合う値だけ戻す", () => {
    for (const broken of ["[1]", "null", "{", "3", '"x"']) {
      stubSession(broken);
      expect(localPrefs.readDrafts()).toEqual({});
    }
    stubSession(JSON.stringify({ bad: { choice: 1, text: "" }, worse: null, good: draft }));
    expect(localPrefs.readDrafts()).toEqual({ good: draft });
  });

  it("保存が使えなくても投げない", () => {
    vi.stubGlobal("sessionStorage", {
      getItem: () => {
        throw new Error("denied");
      },
      setItem: () => {
        throw new Error("quota");
      },
    });
    expect(localPrefs.readDrafts()).toEqual({});
    expect(() => {
      localPrefs.writeDrafts({ k: draft });
    }).not.toThrow();
  });
});

describe("追加の指定の下書き", () => {
  const stored = new Map<string, string>();
  const stub = (): void => {
    vi.stubGlobal("sessionStorage", {
      getItem: (name: string) => stored.get(name) ?? null,
      setItem: (name: string, next: string) => {
        stored.set(name, next);
      },
    });
  };
  const draft = { title: "題", change: "変化", criteria: "一つ" };

  it("そのタブの別の鍵に残して読み戻し、形の合わない値は捨てる", () => {
    stored.clear();
    stub();
    expect(localPrefs.readSteers()).toEqual({});
    localPrefs.writeSteers({ k: draft });
    expect([...stored.keys()]).toEqual(["loop-board-steers"]);
    expect(localPrefs.readSteers()).toEqual({ k: draft });
    stored.set("loop-board-steers", JSON.stringify({ bad: { title: 1 }, good: draft }));
    expect(localPrefs.readSteers()).toEqual({ good: draft });
    stored.set("loop-board-steers", "{");
    expect(localPrefs.readSteers()).toEqual({});
  });

  it("保存が使えなくても投げない", () => {
    vi.stubGlobal("sessionStorage", undefined);
    expect(localPrefs.readSteers()).toEqual({});
    expect(() => {
      localPrefs.writeSteers({ k: draft });
    }).not.toThrow();
  });
});

describe("会話の控え", () => {
  const stored = new Map<string, string>();
  const talks = { k: { lines: [], input: "字", before: null, mended: [] } };

  it("そのタブの別の鍵に残して読み戻し、壊れた控えは空にする", () => {
    vi.stubGlobal("sessionStorage", {
      getItem: (name: string) => stored.get(name) ?? null,
      setItem: (name: string, next: string) => {
        stored.set(name, next);
      },
    });
    expect(localPrefs.readTalks()).toEqual({});
    localPrefs.writeTalks(talks);
    expect([...stored.keys()]).toEqual(["loop-board-talks"]);
    expect(localPrefs.readTalks()).toEqual(talks);
    stored.set("loop-board-talks", "{");
    expect(localPrefs.readTalks()).toEqual({});
  });

  it("保存が使えなくても投げない", () => {
    vi.stubGlobal("sessionStorage", undefined);
    expect(localPrefs.readTalks()).toEqual({});
    expect(() => {
      localPrefs.writeTalks(talks);
    }).not.toThrow();
  });
});

describe("閉じたプロジェクト", () => {
  it("残して読み戻し、壊れた保存と使えない保存は空にする", () => {
    stubStorage(null);
    expect(localPrefs.readClosed()).toEqual([]);
    localPrefs.writeClosed(["a", "おうちアプリ"]);
    expect(localPrefs.readClosed()).toEqual(["a", "おうちアプリ"]);
    for (const broken of ["{}", "[1]", "{"]) {
      stubStorage(broken);
      expect(localPrefs.readClosed()).toEqual([]);
    }
    vi.stubGlobal("localStorage", undefined);
    expect(() => {
      localPrefs.writeClosed(["a"]);
    }).not.toThrow();
  });
});

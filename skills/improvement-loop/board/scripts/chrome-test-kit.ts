import { type ChildProcess, execFileSync } from "node:child_process";
import { existsSync, writeFileSync } from "node:fs";
import { setTimeout as wait } from "node:timers/promises";

export const FAKE = `const { spawn } = require("node:child_process");
const { appendFileSync, chmodSync, mkdirSync, writeFileSync } = require("node:fs");
const stubborn = process.env.STUBBORN === "1";
const ignore = stubborn ? "process.on('SIGTERM',()=>{});" : "";
const g = spawn(process.execPath, ["-e", ignore + "/*guard-fake-grandchild*/setInterval(()=>{},1000)"], { stdio: "ignore" });
if (stubborn) process.on("SIGTERM", () => {});
const dir = (process.argv.find((a) => a.startsWith("--user-data-dir=")) || "").slice(16);
if (process.env.LOCKDIR === "1" && dir) {
  mkdirSync(dir + "/locked");
  writeFileSync(dir + "/locked/f", "x");
  chmodSync(dir + "/locked", 0o500);
}
const line = process.pid + " " + g.pid + " " + dir;
if (process.env.RECORD) appendFileSync(process.env.RECORD, line + "\\n");
console.log(line);
if (process.argv.includes("--dump-dom")) {
  console.log('<pre id="lb-fit">[]|0</pre>');
  setTimeout(() => process.exit(0), 100);
} else {
  setInterval(() => {}, 1000);
}`;

export const writeFake = (path: string): void => {
  writeFileSync(path, FAKE);
};

export const sleep = (ms: number): Promise<void> => new Promise((r) => setTimeout(r, ms));

export const alive = (pid: number): boolean => {
  try {
    process.kill(pid, 0);
    return true;
  } catch {
    return false;
  }
};

/** 改行まで受けてから読む（行の途中で分かれた出力から欠けた PID を作らない） */
export function firstLine(stream: NodeJS.ReadableStream | null, startsWith: string): Promise<string> {
  return new Promise((resolve) => {
    if (stream === null) {
      resolve("");
      return;
    }
    let buf = "";
    stream.on("data", (c: Buffer) => {
      buf += String(c);
      for (const l of buf.split("\n").slice(0, -1)) {
        if (l.startsWith(startsWith)) resolve(l.trim());
      }
    });
  });
}

/** PID は 1 より大きい整数だけ受ける */
export function parsePid(s: string | undefined): number | null {
  const n = Number(s);
  return s !== undefined && Number.isInteger(n) && n > 1 ? n : null;
}

export const FAKE_GRANDCHILD_MARK = "guard-fake-grandchild";
/** 後始末用。生きていて、引数に目印のどれかを含むものにだけ SIGKILL を送る */
export function killIfMarked(pid: number | null, marks: readonly string[]): void {
  if (pid === null || !alive(pid)) return;
  let command = "";
  try {
    command = execFileSync("ps", ["-o", "command=", "-p", String(pid)], { encoding: "utf8" });
  } catch {
    return;
  }
  if (!marks.some((m) => command.includes(m))) return;
  try {
    process.kill(pid, "SIGKILL");
  } catch {}
}

export async function waitUntil(ok: () => boolean, ms = 15_000): Promise<boolean> {
  for (let i = 0; i < ms / 100; i++) {
    if (ok()) return true;
    await sleep(100);
  }
  return ok();
}

export const gone = (pids: readonly number[]): Promise<boolean> => waitUntil(() => pids.every((p) => !alive(p)));
export const goneDirs = (dirs: readonly string[]): Promise<boolean> =>
  waitUntil(() => dirs.every((d) => !existsSync(d)));

export const exitOf = (p: ChildProcess): Promise<{ code: number | null; signal: NodeJS.Signals | null }> =>
  new Promise((resolve) => {
    p.once("exit", (code, signal) => resolve({ code, signal }));
  });

/** 期限を過ぎたら null を返す。先に終わったら時計を止める。残すと、合格の後も期限までプロセスが終わらない */
export async function within<T>(ms: number, work: Promise<T>): Promise<T | null> {
  const clock = new AbortController();
  try {
    return await Promise.race([work, wait(ms, null, { signal: clock.signal })]);
  } finally {
    clock.abort();
  }
}

/** 環境変数の名前は大文字なので、オブジェクトの書き方でなく代入で足す（命名の lint を避ける） */
export function envWith(extra: readonly (readonly [string, string])[]): NodeJS.ProcessEnv {
  const env: NodeJS.ProcessEnv = { ...process.env };
  for (const [k, v] of extra) env[k] = v;
  return env;
}

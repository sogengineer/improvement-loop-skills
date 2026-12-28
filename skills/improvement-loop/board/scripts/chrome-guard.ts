import { spawn } from "node:child_process";
import { rmSync } from "node:fs";
import { join } from "node:path";
import type { Readable } from "node:stream";

const WATCHDOG = join(import.meta.dirname, "chrome-watchdog.ts");
const GRACE_MS = 8000;
const OUTPUT_WAIT_MS = 5000;
const MAX_CAPTURE_BYTES = 64 * 1024 * 1024;
const SIGNALS = ["SIGTERM", "SIGINT", "SIGHUP"] as const;

export const PROFILE_TOKEN = "@PROFILE@";

export type Guarded = {
  readonly stdout: Readable | null;
  readonly pid: number | undefined;
  readonly exited: Promise<void>;
  readonly hasExited: () => boolean;
  readonly onExit: (f: () => void) => void;
  readonly failure: () => Error | null;
  readonly profileDir: () => Promise<string>;
  readonly outputClosed: (ms: number) => Promise<boolean>;
  readonly stop: () => Promise<boolean>;
};

type Live = { readonly stop: () => Promise<boolean> };

const live = new Set<Live>();
let terminating: NodeJS.Signals | null = null;
let installed = false;

/** 起きるはずのない失敗は握りつぶさず、そのまま落とす */
const rethrow = (e: unknown): never => {
  throw e;
};

/** シグナルは印を立てて Chrome を止め、通常の終わりもシグナルの終わりも元のシグナルで自分を止め直す */
function install(): void {
  if (installed) return;
  installed = true;
  const finish = (sig: NodeJS.Signals): void => {
    for (const s of SIGNALS) process.removeAllListeners(s);
    process.kill(process.pid, sig);
  };
  for (const sig of SIGNALS) {
    process.on(sig, () => {
      if (terminating !== null) return;
      terminating = sig;
      Promise.allSettled([...live].map((l) => l.stop()))
        .then(() => {
          finish(sig);
        })
        .catch(rethrow);
    });
  }
  process.on("exit", () => {
    if (terminating !== null) finish(terminating);
  });
}

export type LaunchOptions = {
  readonly profilePrefix?: string;
  readonly capture?: boolean;
  readonly runtime?: string;
  readonly graceMs?: number;
};

export function launchGuarded(cmd: string, args: readonly string[], opts: LaunchOptions = {}): Guarded {
  install();
  if (terminating !== null) {
    throw new Error(`${terminating} を受けて止めている最中なので Chrome を起こさない`);
  }
  const capture = opts.capture === true;
  const grace = opts.graceMs ?? GRACE_MS;
  const proc = spawn(
    opts.runtime ?? process.execPath,
    [WATCHDOG, cmd, opts.profilePrefix ?? "", capture ? "pipe" : "ignore", ...args],
    { detached: true, stdio: ["pipe", capture ? "pipe" : "ignore", "ignore", "pipe"] },
  );
  const pid = proc.pid;
  let failure: Error | null = null;
  let gone = false;
  let dir: string | null = null;
  const goneListeners: (() => void)[] = [];
  const dirWaiters: { resolve: (d: string) => void; reject: (e: Error) => void }[] = [];
  const exited = new Promise<void>((resolve) => {
    goneListeners.push(resolve);
  });
  const markGone = (): void => {
    if (gone) return;
    gone = true;
    for (const f of goneListeners) f();
    for (const w of dirWaiters) w.reject(new Error("見張り役が一時ディレクトリを知らせる前に終わった"));
    dirWaiters.length = 0;
    if (dir !== null && dir !== "") {
      try {
        rmSync(dir, { recursive: true, force: true, maxRetries: 10, retryDelay: 100 });
      } catch {}
    }
    live.delete(entry);
  };
  proc.once("error", (e) => {
    failure = e;
    markGone();
  });
  proc.once("exit", (code) => {
    if (code === 127 && failure === null) failure = new Error("Chrome を起こせなかった（見張り役が 127 で終わった）");
    markGone();
  });
  proc.stdin?.on("error", () => undefined);

  let control = "";
  proc.stdio[3]?.on("data", (c: Buffer) => {
    if (dir !== null) return;
    control += String(c);
    const nl = control.indexOf("\n");
    if (nl < 0 || !control.startsWith("DIR ")) return;
    dir = control.slice(4, nl);
    for (const w of dirWaiters) w.resolve(dir);
    dirWaiters.length = 0;
  });
  proc.stdio[3]?.on("error", () => undefined);

  /** 見張り役がまだ生きている間だけ送る。終わった後の番号へは送らない（exit が来るまで OS は番号を再利用しない） */
  const alive = (): boolean => !gone && pid !== undefined && proc.exitCode === null && proc.signalCode === null;
  const untilGone = (ms: number): Promise<void> =>
    new Promise<void>((resolve) => {
      if (gone) {
        resolve();
        return;
      }
      const t = setTimeout(resolve, ms);
      goneListeners.push(() => {
        clearTimeout(t);
        resolve();
      });
    });
  const send = (target: number, signal: NodeJS.Signals): void => {
    if (!alive()) return;
    try {
      process.kill(target, signal);
    } catch {}
  };
  const doStop = async (): Promise<boolean> => {
    if (pid === undefined) {
      await exited;
      return true;
    }
    if (!alive()) return gone;
    proc.stdin?.end();
    await untilGone(grace);
    send(pid, "SIGTERM");
    await untilGone(grace);
    send(-pid, "SIGKILL");
    await untilGone(grace);
    return gone;
  };
  let stopping: Promise<boolean> | null = null;
  const stop = (): Promise<boolean> => {
    stopping ??= doStop();
    return stopping;
  };
  const entry: Live = { stop };
  if (pid !== undefined) live.add(entry);

  return {
    stdout: proc.stdout,
    pid,
    exited,
    hasExited: () => gone,
    onExit: (f) => {
      if (gone) f();
      else goneListeners.push(f);
    },
    failure: () => failure,
    profileDir: () =>
      new Promise<string>((resolve, reject) => {
        if (dir !== null) resolve(dir);
        else if (gone) reject(new Error("見張り役が一時ディレクトリを知らせる前に終わった"));
        else dirWaiters.push({ resolve, reject });
      }),
    outputClosed: (ms) =>
      new Promise<boolean>((resolve) => {
        const out = proc.stdout;
        if (out === null || out.destroyed || out.readableEnded) {
          resolve(true);
          return;
        }
        const t = setTimeout(() => {
          resolve(false);
        }, ms);
        out.once("close", () => {
          clearTimeout(t);
          resolve(true);
        });
      }),
    stop,
  };
}

export type CaptureOptions = {
  readonly profilePrefix?: string;
  readonly maxBytes?: number;
  readonly graceMs?: number;
  readonly outputWaitMs?: number;
};

/** 出力を集めて終わる Chrome（--dump-dom）。上限超え・時間切れ・出力が閉じない、は止めて例外で返す */
export async function captureGuarded(
  cmd: string,
  args: readonly string[],
  timeoutMs: number,
  opts: CaptureOptions = {},
): Promise<string> {
  const g = launchGuarded(cmd, args, {
    capture: true,
    ...(opts.profilePrefix === undefined ? {} : { profilePrefix: opts.profilePrefix }),
    ...(opts.graceMs === undefined ? {} : { graceMs: opts.graceMs }),
  });
  const maxBytes = opts.maxBytes ?? MAX_CAPTURE_BYTES;
  const chunks: Buffer[] = [];
  let size = 0;
  let why: string | null = null;
  let signalHalted: (confirmed: boolean) => void = () => undefined;
  const halted = new Promise<boolean>((resolve) => {
    signalHalted = resolve;
  });
  const halt = (reason: string): void => {
    if (why !== null) return;
    why = reason;
    g.stop().then(signalHalted).catch(rethrow);
  };
  g.stdout?.on("data", (c: Buffer) => {
    if (why !== null) return;
    if (size + c.length > maxBytes) {
      halt(`出力が上限（${String(maxBytes)} バイト）を超えた`);
      g.stdout?.destroy();
      return;
    }
    chunks.push(c);
    size += c.length;
  });
  const timer = setTimeout(() => {
    halt(`${String(timeoutMs)}ms で終わらない`);
  }, timeoutMs);
  try {
    await Promise.race([g.exited, halted]);
  } finally {
    clearTimeout(timer);
  }
  if (terminating !== null) throw new Error(`${terminating} を受けて測定を止めた`);
  if (why !== null) {
    throw new Error(`${String(why)}ので止めた${g.hasExited() ? "" : "（止まったことを確かめられなかった）"}`);
  }
  const failure = g.failure();
  if (failure !== null) throw failure;
  if (!(await g.outputClosed(opts.outputWaitMs ?? OUTPUT_WAIT_MS))) {
    g.stdout?.destroy();
    throw new Error("Chrome は終わったが出力が閉じない");
  }
  return Buffer.concat(chunks).toString("utf8");
}

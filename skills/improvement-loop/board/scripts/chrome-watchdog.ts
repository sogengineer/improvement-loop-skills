import { spawn } from "node:child_process";
import { mkdtempSync, rmSync, writeSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const STOP_WAIT_MS = 3000;
const SETTLE_MS = 150;
const PROFILE_TOKEN = "@PROFILE@";
const CONTROL_FD = 3;
const [cmd = "", prefix = "", outMode = "ignore", ...rawArgs] = process.argv.slice(2);

/** 起きるはずのない失敗は握りつぶさず、そのまま落とす */
const rethrow = (e: unknown): never => {
  throw e;
};
const sleep = (ms: number): Promise<void> => new Promise((resolve) => setTimeout(resolve, ms));

function killOwnGroup(signal: NodeJS.Signals): void {
  try {
    process.kill(-process.pid, signal);
  } catch {}
}

const dir = prefix === "" ? "" : mkdtempSync(join(tmpdir(), prefix));
try {
  writeSync(CONTROL_FD, `DIR ${dir}\n`);
} catch {}
const args = rawArgs.map((a) => a.replaceAll(PROFILE_TOKEN, dir));

const child = spawn(cmd, args, { stdio: ["ignore", outMode === "pipe" ? "inherit" : "ignore", "ignore"] });
let childGone = false;
const childExited = new Promise<void>((resolve) => {
  child.once("exit", () => {
    childGone = true;
    resolve();
  });
  child.once("error", () => {
    childGone = true;
    resolve();
  });
});

let started = false;
/** 削除の成否にかかわらず、最後のグループへの SIGKILL（と起動失敗の 127）は必ず行う */
async function shutdown(): Promise<void> {
  if (started) return;
  started = true;
  const launched = child.pid !== undefined;
  try {
    if (launched) {
      killOwnGroup("SIGTERM");
      if (!childGone) {
        await Promise.race([childExited, sleep(STOP_WAIT_MS)]);
      }
      await sleep(SETTLE_MS);
    }
  } finally {
    try {
      if (dir !== "") rmSync(dir, { recursive: true, force: true, maxRetries: 10, retryDelay: 100 });
    } catch {}
    if (!launched) process.exit(127);
    killOwnGroup("SIGKILL");
  }
}

for (const sig of ["SIGTERM", "SIGINT", "SIGHUP"] as const) {
  process.on(sig, () => {
    shutdown().catch(rethrow);
  });
}
for (const ev of ["end", "close", "error"] as const) {
  process.stdin.on(ev, () => {
    shutdown().catch(rethrow);
  });
}
process.stdin.resume();
childExited.then(shutdown).catch(rethrow);

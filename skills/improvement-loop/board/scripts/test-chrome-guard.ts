import { type ChildProcess, spawn } from "node:child_process";
import { chmodSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { captureGuarded, launchGuarded, PROFILE_TOKEN } from "./chrome-guard.ts";
import {
  alive,
  envWith,
  exitOf,
  FAKE_GRANDCHILD_MARK,
  firstLine,
  gone,
  goneDirs,
  killIfMarked,
  parsePid,
  sleep,
  waitUntil,
  within,
  writeFake,
} from "./chrome-test-kit.ts";

const failures: string[] = [];
const check = (ok: boolean, what: string): void => {
  if (!ok) failures.push(what);
};

const work = mkdtempSync(join(tmpdir(), "guard-test-"));
const tmpRoot = join(work, "tmp");
mkdirSync(tmpRoot);
const fakePath = join(work, "fake-chrome.cjs");
writeFake(fakePath);
const record = join(work, "record.txt");
const guardPath = join(import.meta.dirname, "chrome-guard.ts");
const runner = join(work, "runner.mts");
writeFileSync(
  runner,
  `import { captureGuarded, launchGuarded, PROFILE_TOKEN } from ${JSON.stringify(guardPath)};
const mode = process.argv[2];
const fakeArgs = [${JSON.stringify(fakePath)}, "--user-data-dir=" + PROFILE_TOKEN];
if (mode === "capture-exit") {
  try {
    await captureGuarded(process.execPath, fakeArgs, 60000, { profilePrefix: "guard-test-run-" });
  } catch {}
  process.exit(0);
}
const g = launchGuarded(process.execPath, fakeArgs, { profilePrefix: "guard-test-run-", capture: true });
g.stdout.on("data", (c) => {
  console.log("PIDS " + String(c).trim() + " " + g.pid);
  if (mode === "throw") throw new Error("測定が途中で落ちた");
});
if (mode === "after-exit") {
  g.exited.then(async () => {
    const sent = [];
    const real = process.kill;
    process.kill = (pid, signal) => {
      if (signal !== 0 && signal !== undefined) sent.push(pid + " " + signal);
      return true;
    };
    await Promise.all([g.stop(), g.stop()]);
    process.kill = real;
    console.log("STOPPED " + sent.length);
  });
}
setInterval(() => {}, 1000);`,
);

const leftovers: number[] = [];
const marks = [work, FAKE_GRANDCHILD_MARK];
type Started = {
  readonly parent: ChildProcess;
  readonly chrome: number | null;
  readonly grandchild: number | null;
  readonly watchdog: number | null;
  readonly pids: number[];
  readonly dir: string;
};
async function startRunner(mode: string, extra: readonly (readonly [string, string])[] = []): Promise<Started> {
  const env = envWith([["TMPDIR", tmpRoot], ["STUBBORN", "0"], ...extra]);
  const parent = spawn(process.execPath, [runner, mode], { stdio: ["ignore", "pipe", "ignore"], env });
  const line = await within(20_000, firstLine(parent.stdout, "PIDS"));
  const [, a, b, dir = "", w] = (line ?? "").split(" ");
  const chrome = parsePid(a);
  const grandchild = parsePid(b);
  const watchdog = parsePid(w);
  const pids = [chrome, grandchild, watchdog].filter((p): p is number => p !== null);
  leftovers.push(...pids);
  check(pids.length === 3 && dir !== "", `${mode}: 起動の行を読めなかった: ${String(line)}`);
  return { parent, chrome, grandchild, watchdog, pids, dir };
}

async function parentDeathCases(): Promise<void> {
  for (const stubborn of [false, true]) {
    const s = await startRunner("idle", [["STUBBORN", stubborn ? "1" : "0"]]);
    const exited = exitOf(s.parent);
    s.parent.kill("SIGKILL");
    await exited;
    const label = `親の SIGKILL${stubborn ? "（SIGTERM を無視する Chrome）" : ""}`;
    check(await gone(s.pids), `${label}で Chrome・孫・見張り役のどれかが残った`);
    check(await goneDirs([s.dir]), `${label}で一時ディレクトリが残った`);
  }

  for (const sig of ["SIGTERM", "SIGINT", "SIGHUP"] as const) {
    const s = await startRunner("idle");
    const exited = exitOf(s.parent);
    s.parent.kill(sig);
    const result = await exited;
    check(result.signal === sig && result.code === null, `${sig} の終わり方が変わった: ${JSON.stringify(result)}`);
    check(await gone(s.pids), `${sig} で親が止まった後に Chrome・孫・見張り役のどれかが残った`);
    check(await goneDirs([s.dir]), `${sig} で一時ディレクトリが残った`);
  }

  const t = await startRunner("throw");
  const thrown = await exitOf(t.parent);
  check(thrown.code === 1, `例外の終わり方が変わった: ${JSON.stringify(thrown)}`);
  check(await gone(t.pids), "例外の経路で Chrome・孫・見張り役のどれかが残った");
  check(await goneDirs([t.dir]), "例外の経路で一時ディレクトリが残った");
}

async function signalExitCase(): Promise<void> {
  writeFileSync(record, "");
  const c = spawn(process.execPath, [runner, "capture-exit"], {
    stdio: "ignore",
    env: envWith([
      ["TMPDIR", tmpRoot],
      ["STUBBORN", "0"],
      ["RECORD", record],
    ]),
  });
  const captured = exitOf(c);
  const started = await waitUntil(() => readFileSync(record, "utf8").includes("\n"));
  check(started, "capture-exit: 偽の Chrome が起きなかった");
  c.kill("SIGTERM");
  const capResult = await within(30_000, captured);
  check(
    capResult?.signal === "SIGTERM" && capResult.code === null,
    `測定の後に process.exit する親で SIGTERM の終わり方が変わった: ${JSON.stringify(capResult)}`,
  );
  const capPids = readFileSync(record, "utf8")
    .trim()
    .split(" ")
    .slice(0, 2)
    .map((p) => parsePid(p))
    .filter((p): p is number => p !== null);
  leftovers.push(...capPids);
  check(await gone(capPids), "capture-exit: SIGTERM の後に Chrome か孫が残った");
}

async function watchdogDiesCases(): Promise<void> {
  const early = await startRunner("after-exit");
  if (early.watchdog !== null) process.kill(early.watchdog, "SIGKILL");
  const afterLine = await within(30_000, firstLine(early.parent.stdout, "STOPPED"));
  check(afterLine === "STOPPED 0", `見張り役が先に死んだ後に stop が kill を送った: ${String(afterLine)}`);
  check(await goneDirs([early.dir]), "見張り役が先に死んでも、親が一時ディレクトリを消すはず");
  for (const p of [early.chrome, early.grandchild]) killIfMarked(p, marks);
  early.parent.kill("SIGKILL");

  if (process.getuid?.() !== 0) {
    const locked = await startRunner("idle", [["LOCKDIR", "1"]]);
    const exited = exitOf(locked.parent);
    locked.parent.kill("SIGKILL");
    await exited;
    check(await gone(locked.pids), "一時ディレクトリの削除が失敗したとき、Chrome か見張り役が残った");
    try {
      chmodSync(join(locked.dir, "locked"), 0o700);
    } catch {}
    rmSync(locked.dir, { recursive: true, force: true });
  }
}

async function launchFailureCases(): Promise<void> {
  const sent: string[] = [];
  const realKill = process.kill;
  process.kill = (pid: number, signal?: string | number): true => {
    if (signal !== 0 && signal !== undefined) sent.push(`${String(pid)} ${String(signal)}`);
    return true;
  };
  try {
    const noRuntime = launchGuarded("/nonexistent/chrome", [], { runtime: "/nonexistent/node" });
    await noRuntime.exited;
    await noRuntime.stop();
    check(noRuntime.failure() !== null, "見張り役を起こせなかった理由が残らなかった");
  } finally {
    process.kill = realKill;
  }
  check(sent.length === 0, `起こせなかったのに kill を送った: ${sent.join(", ")}`);

  const realTmp = process.env["TMPDIR"];
  process.env["TMPDIR"] = tmpRoot;
  const noChrome = launchGuarded("/nonexistent/chrome", [`--user-data-dir=${PROFILE_TOKEN}`], {
    profilePrefix: "launchfail-",
  });
  await noChrome.exited;
  check(noChrome.failure() !== null, "Chrome を起こせなかった理由が残らなかった");
  check(
    await goneDirs(readdirSync(tmpRoot).map((n) => join(tmpRoot, n))),
    "起動に失敗した後に一時ディレクトリが残った",
  );
  check(!readdirSync(tmpRoot).some((n) => n.startsWith("launchfail-")), "起動の失敗で一時ディレクトリが消えなかった");

  const shared = launchGuarded(process.execPath, [fakePath, `--user-data-dir=${PROFILE_TOKEN}`], {
    profilePrefix: "shared-stop-",
  });
  const dirOfShared = await shared.profileDir();
  const a = shared.stop();
  const b = shared.stop();
  check(a === b, "stop を並行に呼ぶと別々の停止が走る");
  check((await a) && shared.hasExited(), "stop が終わりを確かめられなかった");
  check(await goneDirs([dirOfShared]), "stop の後に一時ディレクトリが残った");
  if (realTmp === undefined) delete process.env["TMPDIR"];
  else process.env["TMPDIR"] = realTmp;
}

async function captureCases(): Promise<void> {
  const wanted = "あ日本語い測定";
  const split = `const b = Buffer.from(${JSON.stringify(wanted)});
process.stdout.write(b.subarray(0, 2));
setTimeout(() => { process.stdout.write(b.subarray(2, 8)); setTimeout(() => process.stdout.write(b.subarray(8)), 150); }, 150);`;
  const got = await captureGuarded(process.execPath, ["-e", split], 20_000);
  check(got === wanted, `出力の日本語がチャンクの境目で壊れた: ${JSON.stringify(got)}`);

  process.env["RECORD"] = record;
  writeFileSync(record, "");
  const hang = await captureGuarded(process.execPath, [fakePath], 700).then(
    () => "returned",
    (e: unknown) => String(e),
  );
  check(hang.includes("終わらない"), `capture の時間切れが例外で返らなかった: ${hang}`);
  const hangPids = readFileSync(record, "utf8")
    .trim()
    .split(" ")
    .slice(0, 2)
    .map((p) => parsePid(p))
    .filter((p): p is number => p !== null);
  leftovers.push(...hangPids);
  check(hangPids.length === 2 && (await gone(hangPids)), "capture の時間切れで Chrome か孫が残った");

  const flood = join(work, "flood.cjs");
  writeFileSync(
    flood,
    `require("node:fs").appendFileSync(process.env.RECORD, process.pid + " 0\\n");
const s = "x".repeat(4096);
const t = setInterval(() => { process.stdout.write(s); }, 1);
process.on("SIGTERM", () => { clearInterval(t); process.exit(0); });`,
  );
  writeFileSync(record, "");
  const t0 = Date.now();
  const over = await within(
    20_000,
    captureGuarded(process.execPath, [flood], 60_000, { maxBytes: 20_000 }).then(
      () => "returned",
      (e: unknown) => String(e),
    ),
  );
  check(over?.includes("上限") === true, `出力の上限を超えても例外にならなかった: ${String(over)}`);
  check(Date.now() - t0 < 20_000, "出力の上限を超えた後に止まるまでが長すぎる");
  const floodPid = parsePid(readFileSync(record, "utf8").split(" ")[0]);
  if (floodPid !== null) leftovers.push(floodPid);
  check(floodPid !== null && (await gone([floodPid])), "出力の上限を超えた後にプロセスが残った");

  const lingering = join(work, "lingering.cjs");
  writeFileSync(
    lingering,
    `const { spawn } = require("node:child_process");
const c = spawn(process.execPath, ["-e", "/*LINGER-MARK*/setTimeout(()=>{},20000)"], { detached: true, stdio: ["ignore", "inherit", "ignore"] });
require("node:fs").appendFileSync(process.env.RECORD, c.pid + " 0\\n");
process.stdout.write("x");
process.exit(0);`,
  );
  writeFileSync(record, "");
  const t1 = Date.now();
  const noClose = await within(
    20_000,
    captureGuarded(process.execPath, [lingering], 60_000, { outputWaitMs: 500 }).then(
      () => "returned",
      (e: unknown) => String(e),
    ),
  );
  check(noClose?.includes("閉じない") === true, `出力が閉じないのに例外にならなかった: ${String(noClose)}`);
  check(Date.now() - t1 < 15_000, "出力が閉じないとき、期限内に戻らなかった");
  killIfMarked(parsePid(readFileSync(record, "utf8").split(" ")[0]), ["LINGER-MARK"]);
}

async function main(): Promise<void> {
  await parentDeathCases();
  await signalExitCase();
  await watchdogDiesCases();
  await launchFailureCases();
  await captureCases();
}

try {
  await main();
} finally {
  for (const p of leftovers) killIfMarked(p, marks);
  await sleep(200);
  for (const p of leftovers) check(!alive(p), `試験の後に ${String(p)} が残った`);
  rmSync(work, { recursive: true, force: true });
}
if (failures.length > 0) {
  process.stderr.write(`Chrome を止める部品の試験: ${String(failures.length)} 件\n${failures.join("\n")}\n`);
  process.exit(1);
}
process.stdout.write("Chrome を止める部品の試験: 通った\n");

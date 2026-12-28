import { spawn } from "node:child_process";
import {
  chmodSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import {
  alive,
  envWith,
  exitOf,
  FAKE_GRANDCHILD_MARK,
  gone,
  goneDirs,
  killIfMarked,
  parsePid,
  within,
  writeFake,
} from "./chrome-test-kit.ts";

const failures: string[] = [];
const check = (ok: boolean, what: string): void => {
  if (!ok) failures.push(what);
};

for (const need of ["dist/index.html", "test/fixtures"]) {
  if (!existsSync(need)) {
    process.stderr.write(`Chrome を止める部品（スクリプト経由）の試験: ${need} が無い。build の後に走らせる\n`);
    process.exit(1);
  }
}

const work = mkdtempSync(join(tmpdir(), "guard-scripts-"));
const tmpRoot = join(work, "tmp");
mkdirSync(tmpRoot);
const fakePath = join(work, "fake-chrome.cjs");
writeFake(fakePath);
const shim = join(work, "chrome-shim.sh");
writeFileSync(shim, `#!/bin/sh\nexec "${process.execPath}" "${fakePath}" "$@"\n`);
chmodSync(shim, 0o755);
const marks = [work, FAKE_GRANDCHILD_MARK];
const leftovers: number[] = [];

async function runScript(script: string): Promise<void> {
  const record = join(work, `${script}.record`);
  writeFileSync(record, "");
  const child = spawn(process.execPath, [join(import.meta.dirname, script)], {
    stdio: "ignore",
    env: envWith([
      ["CHROME_BIN", shim],
      ["RECORD", record],
      ["STUBBORN", "0"],
      ["CI", "1"],
      ["TMPDIR", tmpRoot],
    ]),
  });
  const result = await within(180_000, exitOf(child));
  if (result === null) child.kill("SIGKILL");
  check(
    result !== null && result.code !== 0 && result.code !== null,
    `${script} が偽の Chrome で落ちるはずが違った: ${JSON.stringify(result)}`,
  );
  const rows = readFileSync(record, "utf8")
    .split("\n")
    .filter((l) => l !== "")
    .map((l) => l.split(" "));
  check(rows.length > 0, `${script} が偽の Chrome を起こさなかった`);
  const pids = rows.flatMap((r) => [parsePid(r[0]), parsePid(r[1])]).filter((p): p is number => p !== null);
  leftovers.push(...pids);
  check(await gone(pids), `${script} の落ちる経路で Chrome か孫が残った`);
  check(await goneDirs(rows.map((r) => r[2] ?? "")), `${script} の落ちる経路で一時ディレクトリが残った`);
  check(
    readdirSync(tmpRoot).length === 0,
    `${script} の後に一時ディレクトリが残った: ${readdirSync(tmpRoot).join(", ")}`,
  );
}

try {
  await runScript("test-name-fit.ts");
} finally {
  for (const p of leftovers) killIfMarked(p, marks);
  for (const p of leftovers) check(!alive(p), `試験の後に ${String(p)} が残った`);
  rmSync(work, { recursive: true, force: true });
}
if (failures.length > 0) {
  process.stderr.write(
    `Chrome を止める部品（スクリプト経由）の試験: ${String(failures.length)} 件\n${failures.join("\n")}\n`,
  );
  process.exit(1);
}
process.stdout.write("Chrome を止める部品（スクリプト経由）の試験: 通った\n");

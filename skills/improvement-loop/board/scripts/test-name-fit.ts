import { existsSync, readdirSync, readFileSync } from "node:fs";
import { createServer, type ServerResponse } from "node:http";
import { homedir } from "node:os";
import { join } from "node:path";
import { z } from "zod";
import { captureGuarded, PROFILE_TOKEN } from "./chrome-guard.ts";

const WIDTHS = [1440, 1264, 1024, 768, 390];
const EN_WIDTHS = [...WIDTHS, 1280, 1100];
const KANBAN_WIDTHS = [1100, 1016];
const ENDED_WIDTHS = [1264, 1016, 768, 390];
const FEEDS: Readonly<Record<string, string>> = {
  "/board.json": "running-round.board.json",
  "/theme.json": "returned.theme.json",
  "/pulls.json": "open.pulls.json",
  "/pull.json": "open.pull.json",
  "/conflict.json": "open.conflict.json",
  "/make.json": "ready.make.json",
};
const MAKE_FEED = "test/fixtures/ready.make.json";
const MAKE_WINDOWS = [
  "mkidle",
  "mkmade",
  "mkworking",
  "mkstopped",
  "mkother",
  "mkorder",
  "mkclash",
  "mkdrop",
  "mkneeds",
  "mkreview",
] as const;
const MAKE_POSTS: Readonly<Record<string, readonly [number, object]>> = {
  "/make": [
    409,
    {
      result: "not_ready",
      needs: [
        {
          name: "engine",
          fix: "声のエンジンを起こすか、~/.config/improvement-loop/board.json の voiceEngine に起こし方を書く",
        },
        { name: "browser", fix: "Chrome Headless Shell を手元に置き、filmBrowser に場所を書く" },
      ],
      faults: [],
    },
  ],
  "/video": [200, { pick: "p1", name: "video.mp4", size: 7_900_000, public: true }],
};
const ENDED_FEED = "scene6.board.json";
const NAV_OPEN_MAX = 1264;
const REVIEW_AT = 5;
const boardSchema = z.object({
  loops: z.array(
    z.object({
      key: z.string(),
      view: z.object({
        themes: z.array(
          z.object({
            lane: z.string(),
            state: z.string(),
            turns: z.array(z.object({ kind: z.string() })),
            lap: z.number(),
          }),
        ),
      }),
    }),
  ),
});

/** 新設: 測る画面1つ。nav は狭い幅で左の一覧を、window は開く窓か、答えを替えて配る形（流用しない） */
type Shot = { readonly route: string; readonly nav: boolean; readonly window?: z.infer<typeof windowKind> };

const windowKind = z.enum([
  "ask",
  "modes",
  "solve",
  "foot",
  "pick",
  "talk",
  "mute",
  "lost",
  "ended",
  "broken",
  "reply",
  ...MAKE_WINDOWS,
]);
const windowSchema = windowKind.optional();
const WINDOW_WIDTHS = [1440, 390];
const EN_WINDOW_WIDTHS = [...WINDOW_WIDTHS, 1280, 1100];
const REPLY_WIDTH = 390;
const LOST_WIDTHS: ReadonlySet<number> = new Set([1440, 1264]);
const LINKS = 40;
const LANGUAGES = ["ja", "en"] as const;
type Language = (typeof LANGUAGES)[number];
const LINK_NAMES = { ja: "資料", en: "Docs" };
const LONG_LINES = { ja: "長い文".repeat(60), en: "A long sentence to wrap. ".repeat(12) };
const UNHEARD = { ja: "確認できません", en: "Can't check" };

/** 見本の PR は押せない形なので、確かめの窓の回だけ、配る答えを押せる形に替える */
const mergeableText = (body: string): string =>
  body
    .replaceAll('"draft": true', '"draft": false')
    .replace(/"conflict": "[a-z]+"/g, '"conflict": "none"')
    .replace(/"checks": "[a-z]+"/g, '"checks": "passed"')
    .replace(/"blocked": "[a-z]*"/g, '"blocked": ""')
    .replace(/"needed": true/g, '"needed": false');

/** 解消の窓の回だけ、見本の PR をコンフリクトにし、ぶつかった所をその PR の長い名前にする */
const conflictedText = (body: string): string =>
  body
    .replace(/"conflict": "[a-z]+"/g, '"conflict": "found"')
    .replace(/"blocked": "[a-z]*"/g, '"blocked": "conflict"')
    .replace('"number": 227', '"number": 226')
    .replace(
      "apps/api/src/warmup.ts",
      "apps/api/src/a-very-long-file-name-that-has-no-break-points-at-all.integration.ts",
    );

/** 下の欄の回だけ、欄がいちばん高くなるコンフリクトの形で、リンクの並ぶ長い本文にする */
const linkedText = (body: string, language: Language): string =>
  conflictedText(body).replace(
    '"body": "',
    `"body": "${`[${LINK_NAMES[language]}](https://example.com/notes)\\n\\n`.repeat(LINKS)}`,
  );

/** 聞けない回だけ、記録の draft を外す。draft のままだと、聞けないことを示すバッジが出ない */
const listedText = (body: string): string => body.replaceAll('"state": "draft"', '"state": "open"');

/** 会話のできないループの回だけ、追加の指定を会話の無い形にする */
const muteText = (body: string): string => body.replaceAll('"talks": true', '"talks": false');

/** 会話の回だけ、折れる所の無い語を含む会話を、開く前のタブに残しておく */
function keptTalk(route: string, language: Language): string {
  const asked = new URLSearchParams(route);
  const key = JSON.stringify([asked.get("loop") ?? "", asked.get("item") ?? ""]);
  const long = `https://example.com/${"a-very-long-word".repeat(12)}\n${LONG_LINES[language]}`;
  const lines = (["human", "ai", "human", "ai"] as const).map((from) => ({ from, text: long }));
  const draft = { title: "", change: "a", criteria: "" };
  const kept = JSON.stringify({ [key]: { lines, input: long, before: draft, mended: ["change", "criteria"] } });
  return `<script>sessionStorage.setItem("loop-board-talks", ${JSON.stringify(kept)})</script>`;
}

/** 範囲は「すべて」とループ1つ。引き出しは、問い・エスカレーション・戻った道と、別の駅を見る形。完了は一覧と中身。追加の指定は宛先がある形 */
function routesOf(board: string): readonly string[] {
  const [loop] = boardSchema.parse(JSON.parse(board)).loops;
  if (loop === undefined) {
    throw new Error("見本にループが無い");
  }
  const { themes } = loop.view;
  const picks = [
    themes.find((t) => t.turns[0]?.kind === "question"),
    themes.find((t) => t.turns[0]?.kind === "escalation"),
    themes.find((t) => t.lap > 1),
  ];
  const chosen = `loop=${encodeURIComponent(loop.key)}`;
  const drawers = picks.flatMap((t) => (t === undefined ? [] : [`${chosen}&item=${encodeURIComponent(t.lane)}`]));
  const elsewhere = drawers.slice(0, 1).map((route) => `${route}&at=${String(REVIEW_AT)}`);
  const back = drawers.slice(-1).map((route) => `${route}&at=${String(REVIEW_AT)}`);
  const ended = themes.find((t) => t.state === "awaiting_merge");
  const done = ended === undefined ? [] : [`${chosen}&view=done&item=${encodeURIComponent(ended.lane)}`];
  const steer = drawers.slice(-1).map((route) => route.replace("&item=", "&view=steer&item="));
  return ["", chosen, ...drawers, ...elsewhere, ...back, "view=done", ...done, ...steer];
}

/** 進捗だけは5列のまま狭くなる幅も、終わった周は3列の一番狭い幅と1列の幅も測る。どちらも一覧は畳んだまま */
function progressShots(routes: readonly string[]): readonly { readonly width: number; readonly shot: Shot }[] {
  const progress = routes.filter((route) => !route.includes("item=") && !route.includes("view="));
  const narrow = KANBAN_WIDTHS.flatMap((width) => progress.map((route) => ({ width, shot: { route, nav: false } })));
  const ended = ENDED_WIDTHS.flatMap((width) =>
    progress
      .filter((route) => route !== "")
      .map((route) => ({ width, shot: { route, nav: false, window: "ended" as const } })),
  );
  return [...narrow, ...ended];
}

/** 一覧を畳む幅だけ、一覧を開いた形も測る。窓は広い幅と狭い幅の1つずつ */
function shotsOf(width: number, routes: readonly string[], windowWidths: readonly number[]): readonly Shot[] {
  const closed = routes.map((route) => ({ route, nav: false }));
  const plain = routes.filter((route) => !route.includes("item="));
  const item = routes.filter((route) => route.includes("view=done&item="));
  const steer = routes.filter((route) => route.includes("view=steer"));
  const windows: readonly Shot[] = windowWidths.includes(width)
    ? [
        ...(["ask", "modes"] as const).map((window) => ({ route: "view=done", nav: false, window })),
        { route: "", nav: false, window: "broken" as const },
        ...item.flatMap((route) => (["solve", "foot"] as const).map((window) => ({ route, nav: false, window }))),
        ...steer.flatMap((route) =>
          (["pick", "talk", "mute"] as const).map((window) => ({ route, nav: false, window })),
        ),
      ]
    : [];
  const opened = width < NAV_OPEN_MAX ? [...closed, ...plain.map((route) => ({ route, nav: true }))] : closed;
  const lost: readonly Shot[] = LOST_WIDTHS.has(width) ? [{ route: "", nav: false, window: "lost" }] : [];
  const replies: readonly Shot[] =
    width === REPLY_WIDTH
      ? routes
          .filter((route) => route.includes("item=") && !route.includes("view="))
          .map((route) => ({ route, nav: false, window: "reply" as const }))
      : [];
  const making: readonly Shot[] = windowWidths.includes(width)
    ? item.flatMap((route) => MAKE_WINDOWS.map((window) => ({ route, nav: false, window })))
    : [];
  return [...opened, ...windows, ...lost, ...replies, ...making];
}

const MIME: Readonly<Record<string, string>> = { ".js": "text/javascript", ".css": "text/css", ".html": "text/html" };
const ANSWER_META = '<head><meta name="loop-board-answer" content="fit">';
const fitSchema = z.array(z.object({ text: z.string(), box: z.number(), content: z.number() }));

const MEASURE = `<script>setTimeout(() => {
  const asked = new URLSearchParams(location.search);
  if (asked.has("nav")) document.querySelector(".lb-nav-toggle")?.click();
  if (asked.has("ask")) document.querySelector(".lb-done-every")?.click();
  if (asked.has("modes")) document.querySelector(".lb-modes-open")?.click();
}, 2000);
setTimeout(() => {
  const asked = new URLSearchParams(location.search);
  const act = (at) => document.querySelectorAll(".lb-make > .lb-video-acts > button")[at]?.click();
  if (asked.has("mkorder") || asked.has("mkclash")) act(1);
  if (asked.has("mkneeds") || asked.has("mkreview")) act(0);
  if (asked.has("mkdrop")) document.querySelector(".lb-make > .lb-video-acts > .lb-danger")?.click();
}, 2300);
setTimeout(() => {
  const asked = new URLSearchParams(location.search);
  if (!asked.has("mkorder") && !asked.has("mkclash")) return;
  for (const one of document.querySelectorAll(".lb-make-dialog [aria-expanded=false]")) one.click();
}, 2600);
setTimeout(() => {
  const asked = new URLSearchParams(location.search);
  if (asked.has("ask")) document.querySelector(".lb-pick-bar button:last-of-type")?.click();
  if (asked.has("solve")) document.querySelector(".lb-solve-open")?.click();
  if (asked.has("pick")) document.querySelector(".lb-steer-pick")?.click();
  if (asked.has("talk")) document.querySelector(".lb-talk-now button")?.click();
}, 2500);
setTimeout(() => {
  const asked = new URLSearchParams(location.search);
  const spots = ".lb-head, .lb-head *, .lb-attention, .lb-attention *, .lb-nav, .lb-nav *, .lb-title, .lb-title *, "
    + ".lb-chips, .lb-chips *, .lb-card-foot, .lb-card-foot *, .lb-col-head, .lb-col-head *, "
    + ".lb-col-ready, .lb-col-ready *, .lb-card-go, .lb-card-go *, "
    + ".lb-figures, .lb-figures *, .lb-final, .lb-final *, .lb-folds, .lb-folds *, "
    + ".lb-drawer-head h2, .lb-drawer-head h2 *, .lb-drawer button, .lb-drawer button *, .lb-station-text > span, "
    + ".lb-handoff, .lb-handoff *, .lb-purpose, .lb-purpose *, .lb-elsewhere, .lb-elsewhere *, "
    + ".lb-done-tools, .lb-done-tools *, .lb-done-head, .lb-done-head *, .lb-done-row, .lb-done-row *, "
    + ".lb-pull-head, .lb-pull-head *, .lb-pull-facts, .lb-pull-facts *, .lb-body-parts, .lb-body-parts *, "
    + ".lb-merge-note, .lb-merge-note *, .lb-pick-bar, .lb-pick-bar *, .lb-pull-actions, .lb-pull-actions *, "
    + ".lb-pull-foot, .lb-pull-foot *, "
    + ".lb-pull-why, .lb-ask, .lb-ask *, .lb-modes, .lb-modes *, "
    + ".lb-steer, .lb-steer *:not(.lb-steer-picked *), .lb-notice, .lb-notice *, "
    + ".lb-make, .lb-make *:not(audio, video), .lb-video-ask, .lb-video-ask *:not(video)";
  const all = [...document.querySelectorAll(spots)];
  const widthOf = (e) => (e.matches("[data-light]") ? e.firstElementChild : e).scrollWidth;
  const out = all.filter((e) => e.clientWidth > 1 && widthOf(e) > e.clientWidth + 1)
    .map((e) => ({ text: e.textContent.trim(), box: e.clientWidth, content: widthOf(e) }));
  const columns = [...document.querySelectorAll(".lb-drawer-main, .lb-drawer-side, .lb-drawer-body, .lb-done-scroll, .lb-pull, .lb-ask, .lb-modes, .lb-steer-form, .lb-steer-now, .lb-talk, .lb-talk-now-body, .lb-talk-scroll")]
    .filter((e) => e.getClientRects().length > 0);
  const drawer = columns[0]?.getBoundingClientRect();
  const names = [...document.querySelectorAll(".lb-drawer .lb-station-text, .lb-drawer .lb-rail-label")]
    .map((e) => ({ text: e.textContent.trim(), rect: e.getBoundingClientRect() }))
    .filter((n) => n.rect.width > 0);
  for (const [i, n] of names.entries()) {
    const past = n.rect.left < drawer.left - 1 || n.rect.right > drawer.right + 1;
    const hit = names.slice(i + 1).some((o) => n.rect.left < o.rect.right - 1 && o.rect.left < n.rect.right - 1
      && n.rect.top < o.rect.bottom - 1 && o.rect.top < n.rect.bottom - 1);
    if (past || hit) out.push({ text: n.text, box: Math.round(n.rect.left), content: Math.round(n.rect.right) });
  }
  for (const column of columns) {
    if (column.scrollWidth > column.clientWidth) out.push({ text: column.className, box: column.clientWidth, content: column.scrollWidth });
  }
  if (asked.has("reply")) {
    const head = document.querySelector(".lb-drawer-head");
    const inner = drawer.right - parseFloat(getComputedStyle(head).paddingRight);
    for (const e of head.querySelectorAll(".lb-outline")) {
      const right = e.getBoundingClientRect().right;
      if (right > inner + 1) out.push({ text: "右の余白が無い: " + e.textContent.trim(), box: Math.round(inner), content: Math.round(right) });
    }
    for (const e of document.querySelectorAll(".lb-drawer-head button, .lb-drawer-head a")) {
      const rect = e.getBoundingClientRect();
      if (rect.width > 0 && (rect.left < drawer.left - 1 || rect.right > drawer.right + 1)) {
        out.push({ text: "引き出しの外: " + e.textContent.trim(), box: Math.round(drawer.right), content: Math.round(rect.right) });
      }
    }
  }
  const page = document.documentElement;
  if (page.lang === "en") {
    for (const e of document.querySelectorAll(".lb-nav-name, .lb-station-name, .lb-rail-label, .lb-chip, .lb-col-head h2")) {
      const walker = document.createTreeWalker(e, NodeFilter.SHOW_TEXT);
      for (let node = walker.nextNode(); node !== null; node = walker.nextNode()) {
        for (const word of node.nodeValue.matchAll(/[A-Za-z]+/g)) {
          const range = document.createRange();
          range.setStart(node, word.index);
          range.setEnd(node, word.index + word[0].length);
          const lines = range.getClientRects().length;
          if (lines > 1) out.push({ text: "単語の途中で折れた: " + word[0], box: e.clientWidth, content: lines });
        }
      }
    }
  }
  if (page.scrollWidth > page.clientWidth) out.push({ text: "page", box: page.clientWidth, content: page.scrollWidth });
  const seen = (selector) => (document.querySelector(selector)?.getBoundingClientRect().height ?? 0) > 0;
  const narrow = page.clientWidth < ${String(NAV_OPEN_MAX)};
  const done = location.hash.includes("view=done");
  const steer = location.hash.includes("view=steer");
  const opened = location.hash.includes("item=");
  const two = page.clientWidth >= 1024;
  const ready = document.querySelector(".lb-col-ready");
  const kanban = [".lb-col-head", ".lb-title"].every(seen) && (!opened || (names.length > 0 && seen(".lb-handoff")))
    && ((ready?.textContent ?? "") === "") === asked.has("lost");
  const closed = [".lb-final-top", ".lb-groups", ".lb-token", ".lb-deferred-title"].every(seen);
  const ended = seen(".lb-done-row") === (two || !opened) && seen(".lb-pull-body") === (two || opened);
  const form = asked.has("mute") ? [".lb-steer-now h2"] : [".lb-talk-now button", ".lb-talk-log article", ".lb-talk-send"];
  const steered = [".lb-steer-pick", ".lb-steer-fields textarea", ...form].every(seen);
  const broken = asked.has("broken") && seen(".lb-notice button");
  const loaded = broken || page.clientWidth === Number(frameElement.width) && seen(".lb-head-title h3") && seen(".lb-nav-toggle") === narrow
    && seen(".lb-nav-link") === (!narrow || asked.has("nav"))
    && (asked.has("ended") ? closed : steer ? steered : done ? ended : kanban)
    && (!asked.has("lost") || [...document.querySelectorAll(".lb-card .lb-chip")].some((e) => e.textContent.trim() === (document.documentElement.lang === "en" ? ${JSON.stringify(UNHEARD.en)} : ${JSON.stringify(UNHEARD.ja)})))
    && (!asked.has("reply") || seen(".lb-drawer-acts .lb-outline"))
    && (!asked.has("ask") || seen(".lb-ask .lb-numbered > li"))
    && (!asked.has("modes") || seen(".lb-mode-list > li"))
    && (!asked.has("solve") || seen(".lb-solve .lb-spot"))
    && (!asked.has("foot") || (seen(".lb-pull-foot .lb-solve-open") && document.querySelectorAll(".lb-pull-body a").length >= ${String(LINKS)}))
    && (!asked.has("pick") || seen(".lb-steer-option"))
    && (!(asked.has("mkorder") || asked.has("mkclash")) || document.querySelectorAll(".lb-make-dialog .lb-make-field").length === 9)
    && (!asked.has("mkclash") || seen(".lb-make-dialog .lb-make-field [role=alert]"))
    && (!asked.has("mkdrop") || seen(".lb-confirm .lb-danger"))
    && (!asked.has("mkneeds") || seen(".lb-ask .lb-make-list > li"))
    && (!asked.has("mkreview") || seen(".lb-video-ask .lb-make-summary"))
    && (!asked.has("mkmade") || seen(".lb-make .lb-video-player"))
    && (!asked.has("mkworking") || seen(".lb-make-steps > li"))
    && (!(asked.has("mkidle") || asked.has("mkstopped") || asked.has("mkother")) || seen(".lb-make > .lb-video-acts"))
    && (!asked.has("talk") || (seen(".lb-talk-now-body") && seen(".lb-steer-swap") && document.querySelectorAll(".lb-talk-log article").length === 5));
  if (ready !== null) {
    const heights = [["", "false"], ["あ", "false"], ["あ", "true"]].map(([said, some]) => {
      ready.textContent = said;
      ready.dataset.some = some;
      return ready.getBoundingClientRect().height;
    });
    const [low, high] = [Math.min(...heights), Math.max(...heights)];
    if (high - low > 0.5) out.push({ text: "lb-col-ready（空・0件・1件以上の高さ）", box: low, content: high });
  }
  const foot = document.querySelector(".lb-pull-foot");
  const edge = () => foot.getBoundingClientRect();
  if (foot !== null && edge().height > 0 && !asked.has("nav")) {
    if (edge().bottom > innerHeight + 1) out.push({ text: "lb-pull-foot", box: innerHeight, content: Math.round(edge().bottom) });
    const lower = (e) => Math.round(e.getBoundingClientRect().bottom);
    const under = [...document.querySelectorAll(".lb-pull > :not(.lb-pull-foot) :is(a, button, input, summary)")].find((e) => {
      e.focus();
      return document.activeElement === e && lower(e) > edge().top + 1;
    });
    if (under !== undefined) out.push({ text: "focus: " + under.textContent.trim(), box: Math.round(edge().top), content: lower(under) });
  }
  const pre = document.createElement("pre");
  pre.id = "lb-fit";
  pre.textContent = JSON.stringify(out) + "|" + (loaded ? all.length : 0);
  parent.document.body.append(pre);
}, 3000);</script>`;

function chromePath(): string | null {
  const cache = join(homedir(), "Library/Caches/ms-playwright");
  const bundled = existsSync(cache)
    ? readdirSync(cache)
        .filter((n) => n.startsWith("chromium-"))
        .map((n) =>
          join(cache, n, "chrome-mac-arm64/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing"),
        )
    : [];
  const candidates = [
    process.env["CHROME_BIN"] ?? "",
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
    "/usr/bin/google-chrome",
    "/usr/bin/chromium",
    ...bundled,
  ];
  return candidates.find((p) => p !== "" && existsSync(p)) ?? null;
}

/** Chrome の窓は約 500px より狭くならず、バーも幅を取りうるので、決めた幅の枠の中に置き、バーを隠して測る */
function frameOf(width: number, shot: Shot): string {
  const flag = shot.window ?? (shot.nav ? "nav" : "");
  const src = `/${flag === "" ? "" : `?${flag}`}#${shot.route}`.replaceAll("&", "&amp;");
  return `<!doctype html><body><iframe src="${src}" width="${String(width)}" height="900" frameborder="0"></iframe></body>`;
}

async function measure(chrome: string, port: number, width: number, shot: Shot): Promise<string> {
  const query = new URLSearchParams({
    width: String(width),
    route: shot.route,
    ...(shot.nav ? { nav: "" } : {}),
    ...(shot.window === undefined ? {} : { window: shot.window }),
  });
  const url = `http://127.0.0.1:${String(port)}/frame?${query.toString()}`;
  const args = [
    "--headless=new",
    "--disable-gpu",
    "--hide-scrollbars",
    "--window-size=1500,950",
    "--virtual-time-budget=8000",
  ];
  const stdout = await captureGuarded(
    chrome,
    [...args, `--user-data-dir=${PROFILE_TOKEN}`, "--dump-dom", url],
    60_000,
    {
      profilePrefix: "name-fit-",
    },
  );
  const found = /<pre id="lb-fit">(.*?)<\/pre>/s.exec(stdout);
  return (found?.[1] ?? "").replaceAll("&quot;", '"');
}

function judge(raw: string): string | null {
  const [json = "", count = "0"] = raw.split("|");
  if (Number(count) === 0) {
    return "データを読んだ頭の行・一覧・列の見出し・カードの題・引き出しの駅・完了の行と本文・追加の指定の欄・会話・終わった周の数字が描かれなかった";
  }
  const over = fitSchema.parse(JSON.parse(json));
  return over.length === 0
    ? null
    : over.map((o) => `${o.text}: 枠 ${String(o.box)} < 中身 ${String(o.content)}`).join(" / ");
}

function askedShot(query: URLSearchParams): Shot {
  const window = windowSchema.parse(query.get("window") ?? undefined);
  return { route: query.get("route") ?? "", nav: query.has("nav"), ...(window && { window }) };
}

const EDITS: Readonly<Partial<Record<z.infer<typeof windowKind>, (body: string, language: Language) => string>>> = {
  solve: conflictedText,
  foot: linkedText,
  mute: muteText,
  lost: listedText,
};

/** 英語の回は、記録の字も英語の見本にする */
const fixtureOf = (name: string, language: Language): string =>
  `test/fixtures/${language === "en" ? "en-" : ""}${name}`;

const REFUSED: Readonly<Partial<Record<z.infer<typeof windowKind>, string>>> = {
  lost: "/pulls.json",
  broken: "/board.json",
};

/** 終わった周の回だけ、全部がマージ済みの見本を配る */
const feedOf = (path: string, window: Shot["window"], language: Language): string | undefined => {
  if (path === "/make.json") {
    return MAKE_FEED;
  }
  const name = path === "/board.json" && window === "ended" ? ENDED_FEED : FEEDS[path];
  return name === undefined ? undefined : fixtureOf(name, language);
};

const LONG_WORD = "折れたレシートの合計も読み取れますか".repeat(3);

const sampleSchema = z.looseObject({ made: z.looseObject({ order: z.looseObject({}) }) });

/** 回ごとに、様子の見本を欄の形に替える。PR は開いている中身の見本に合わせる */
function makeBody(body: string, window: Shot["window"]): string {
  const sample = sampleSchema.parse(JSON.parse(body));
  const made = { ...sample.made, number: 226 };
  const next = { ...made, id: "n1", notes: null };
  const idle = { status: "idle", made: null, next: null, last: null };
  const failure = { kind: "voice_unavailable", field: "voice", message: LONG_WORD, resumable: false };
  const shapes: Readonly<Partial<Record<string, object>>> = {
    mkidle: idle,
    mkorder: idle,
    mkneeds: idle,
    mkclash: { ...idle, last: { ...made, order: { ...made.order, title: "短い題" } } },
    mkworking: {
      status: "working",
      made: null,
      next: { ...next, progress: { step: "voice", startedAt: Date.now() - 720_000 } },
    },
    mkstopped: { status: "stopped", made: null, next: { ...next, failure } },
    mkother: { made: { ...made, number: 999 } },
  };
  return JSON.stringify({ ...sample, made, last: made, ...shapes[window ?? ""] });
}

/** EDITS に無い回は、見本のまま配る */
function feedBody(feed: string, path: string, window: Shot["window"], language: Language): string {
  const body = readFileSync(feed, "utf8");
  if (path === "/make.json") {
    return makeBody(body, window);
  }
  if (window === "ask") {
    return path.startsWith("/pull") ? mergeableText(body) : body;
  }
  return window === undefined ? body : (EDITS[window]?.(body, language) ?? body);
}

/** 測る言語は、Chrome の言語によらず保存で決める。追加の指定と送れる引き出しだけ、送る欄の出る頭にする */
function headOf({ route, window }: Shot, language: Language): string {
  const kept = `<script>localStorage.setItem("loop-board-language", "${language}")</script>`;
  const sends = window === "reply" || window === "mkneeds" || window === "mkreview";
  if (!route.includes("view=steer") && !sends) {
    return `<head>${kept}`;
  }
  return (window === "talk" ? ANSWER_META + keptTalk(route, language) : ANSWER_META) + kept;
}

/** 1つの言語の見本で測る画面の並び。英語は窓も決めた幅の全部で開く */
function plannedShots(language: Language): readonly { readonly width: number; readonly shot: Shot }[] {
  const routes = routesOf(readFileSync(fixtureOf(FEEDS["/board.json"] ?? "", language), "utf8"));
  const [widths, windowWidths] = language === "en" ? [EN_WIDTHS, EN_WINDOW_WIDTHS] : [WIDTHS, WINDOW_WIDTHS];
  const progress = progressShots(routes).filter(
    ({ width, shot }) => shot.window !== undefined || !widths.includes(width),
  );
  return [
    ...widths.flatMap((width) => shotsOf(width, routes, windowWidths).map((shot) => ({ width, shot }))),
    ...progress,
  ];
}

/** 断る回の読みと、解説動画の欄から送る操作には、決めた返りを返して終える */
function answered(
  { method, path }: { readonly method: string | undefined; readonly path: string },
  window: Shot["window"],
  res: ServerResponse,
): boolean {
  if (window !== undefined && REFUSED[window] === path) {
    res.writeHead(503).end();
    return true;
  }
  const posted = method === "POST" ? MAKE_POSTS[path] : undefined;
  if (posted !== undefined) {
    res.writeHead(posted[0], { "content-type": "application/json" }).end(JSON.stringify(posted[1]));
  }
  return posted !== undefined;
}

/** 1つの言語で全部の画面を順に測り、収まらなかった画面を返す */
async function failuresOf(
  chrome: string,
  port: number,
  language: Language,
  shots: readonly { readonly width: number; readonly shot: Shot }[],
): Promise<readonly string[]> {
  const failures: string[] = [];
  for (const { width, shot } of shots) {
    const verdict = judge(await measure(chrome, port, width, shot));
    if (verdict !== null) {
      const opened = shot.window === undefined ? "" : `（窓 ${shot.window} を開く）`;
      failures.push(
        `${language} 幅 ${String(width)} #${shot.route}${shot.nav ? "（一覧を開く）" : ""}${opened}: ${verdict}`,
      );
    }
  }
  return failures;
}

async function main(): Promise<number> {
  const chrome = chromePath();
  if (chrome === null) {
    process.stdout.write("名前の収まりの測定: Chrome が無いので飛ばした（CHROME_BIN で指せる）\n");
    return 0;
  }
  const page = readFileSync("dist/index.html", "utf8").replace("</body>", `${MEASURE}</body>`);
  let opening: Shot["window"];
  let head = "<head>";
  let language: Language = "ja";
  const server = createServer((req, res) => {
    const { pathname: path, searchParams: query } = new URL(req.url ?? "/", "http://x");
    const send = (type: string, body: string | Buffer): void => {
      res.writeHead(200, { "content-type": type });
      res.end(body);
    };
    const feed = feedOf(path, opening, language);
    if (answered({ method: req.method, path }, opening, res)) {
      return;
    }
    if (feed !== undefined) {
      send("application/json", feedBody(feed, path, opening, language));
    } else if (path === "/frame") {
      const shot = askedShot(query);
      opening = shot.window;
      head = headOf(shot, language);
      send("text/html", frameOf(Number(query.get("width")), shot));
    } else if (path === "/" || path === "/index.html") {
      send(
        "text/html; charset=utf-8",
        page.replace("<head>", () => head),
      );
    } else if (existsSync(join("dist", path))) {
      send(MIME[path.slice(path.lastIndexOf("."))] ?? "application/octet-stream", readFileSync(join("dist", path)));
    } else {
      res.writeHead(404).end();
    }
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  const address = server.address();
  const port = typeof address === "object" && address !== null ? address.port : 0;
  let measured = 0;
  const failures: string[] = [];
  for (const one of LANGUAGES) {
    language = one;
    const shots = plannedShots(one);
    measured += shots.length;
    failures.push(...(await failuresOf(chrome, port, one, shots)));
  }
  server.close();
  if (failures.length > 0) {
    process.stderr.write(`名前の収まりの測定: ${String(failures.length)} 件\n${failures.join("\n")}\n`);
    return 1;
  }
  process.stdout.write(`名前の収まりの測定: ${String(measured)} 通りで収まった\n`);
  return 0;
}

process.exit(await main());

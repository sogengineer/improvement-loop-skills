/** 新設: 画面で見ている範囲。すべて・プロジェクト・ループ1つ（流用しない） */
export type Scope =
  | { readonly kind: "all" }
  | { readonly kind: "project"; readonly id: string }
  | { readonly kind: "loop"; readonly key: string };

/** 新設: 開いている要求。レーンの名はループをまたいで重なるので、ループと組にする（流用しない） */
export type Item = { readonly loop: string; readonly lane: string };

/** 新設: URL が持つ画面の位置（流用しない） */
export type Route = {
  readonly scope: Scope;
  readonly item: Item | null;
  readonly view?: "done" | "steer";
  readonly at?: number;
};

export const EMPTY_ROUTE: Route = { scope: { kind: "all" }, item: null };

export const ROUND_LANE = "round";

/** 壊れた % の並びでも落ちずに、読めない値は無いものとして扱う */
function decode(text: string): string | null {
  try {
    return decodeURIComponent(text.replaceAll("+", " "));
  } catch {
    return null;
  }
}

function pairs(hash: string): Map<string, string> {
  const out = new Map<string, string>();
  for (const part of hash.replace(/^#/, "").split("&")) {
    const at = part.indexOf("=");
    const key = decode(at < 0 ? part : part.slice(0, at));
    const value = decode(at < 0 ? "" : part.slice(at + 1));
    if (key !== null && value !== null && key !== "" && !out.has(key)) {
      out.set(key, value);
    }
  }
  return out;
}

/** loop と project が両方あれば loop を取る */
function scopeOf(p: ReadonlyMap<string, string>): Scope {
  const key = p.get("loop");
  if (key) {
    return { kind: "loop", key };
  }
  const id = p.get("project");
  return id ? { kind: "project", id } : { kind: "all" };
}

/** in の無い item は、範囲がループのときだけ、そのループの物とみなす */
function itemOf(p: ReadonlyMap<string, string>, scope: Scope): Item | null {
  const lane = p.get("item");
  const loop = p.get("in") || (scope.kind === "loop" ? scope.key : null);
  return lane && loop !== null ? { loop, lane } : null;
}

/** 0以上の整数の字だけを読む。桁が多すぎて丸まる値も無いものとする */
function stopOf(text: string | undefined): number | null {
  const at = Number(text);
  return text !== undefined && /^(?:0|[1-9]\d*)$/.test(text) && Number.isSafeInteger(at) ? at : null;
}

/** view が無いと進捗。exactOptionalPropertyTypes のため、欄ごと足すかどうかで分ける */
export const viewOf = (view: Route["view"]): Pick<Route, "view"> => (view === undefined ? {} : { view });

/** 左の一覧で範囲を替えたときに保つ画面。追加の指定は宛先が範囲に付くので保たない */
export const keptView = (view: Route["view"]): "done" | undefined => (view === "done" ? view : undefined);

const viewNamed = (name: string | undefined): Route["view"] => (name === "done" || name === "steer" ? name : undefined);

/** 道を持つのは進捗の引き出しだけなので、ほかの画面では at を読まない */
export function parseRoute(hash: string): Route {
  const p = pairs(hash);
  const scope = scopeOf(p);
  const item = itemOf(p, scope);
  const view = viewNamed(p.get("view"));
  const at = item === null || view !== undefined ? null : stopOf(p.get("at"));
  const route = { scope, item, ...viewOf(view) };
  return at === null ? route : { ...route, at };
}

const param = (name: string, value: string): string => `${name}=${encodeURIComponent(value)}`;

function scopeParams(scope: Scope): readonly string[] {
  switch (scope.kind) {
    case "all":
      return [];
    case "project":
      return [param("project", scope.id)];
    case "loop":
      return [param("loop", scope.key)];
  }
}

function itemParams({ scope, item, view, at }: Route): readonly string[] {
  if (item === null) {
    return [];
  }
  const own = scope.kind === "loop" && scope.key === item.loop;
  const stop = at === undefined || view !== undefined ? [] : [param("at", String(at))];
  return [param("item", item.lane), ...(own ? [] : [param("in", item.loop)]), ...stop];
}

export function formatRoute(route: Route): string {
  const view = route.view === undefined ? [] : [param("view", route.view)];
  return `#${[...scopeParams(route.scope), ...view, ...itemParams(route)].join("&")}`;
}

/** Esc で戻る先。引き出しだけを閉じる。追加の指定では、変換の取り消しで画面を替えない */
export function escapeTarget(route: Route): Route | null {
  return route.item === null || route.view !== undefined ? null : { scope: route.scope, item: null };
}

export function sameScope(a: Scope, b: Scope): boolean {
  return formatRoute({ scope: a, item: null }) === formatRoute({ scope: b, item: null });
}

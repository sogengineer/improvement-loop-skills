import type { MakeOrder, MakeVoice } from "@/contract/loop-board.types";

/** 新設: 注文を欄の並びに平らにした形。画面は欄ごとに直す（流用しない: 送る形は入れ子） */
export type FlatOrder = {
  readonly who: string | null;
  readonly knows: readonly string[] | null;
  readonly message: string | null;
  readonly include: MakeOrder["include"];
  readonly avoid: readonly string[];
  readonly title: string | null;
  readonly voice: MakeOrder["voice"];
  readonly speed: number | null;
  readonly example: string | null;
  readonly note: string | null;
};

export type OrderField = keyof FlatOrder;
export type OrderEdits = Partial<FlatOrder>;
export type Origin = "previous" | "pr" | "chosen" | "auto";

export const MAIN_FIELDS = ["who", "message", "include", "title", "voice", "speed"] as const;
export const MORE_FIELDS = ["knows", "avoid", "example", "note"] as const;
const FIELDS: readonly OrderField[] = [...MAIN_FIELDS, ...MORE_FIELDS];
const CARRIED: ReadonlySet<OrderField> = new Set(["who", "knows", "voice", "speed"]);

export const AUTO: FlatOrder = {
  who: null,
  knows: null,
  message: null,
  include: null,
  avoid: [],
  title: null,
  voice: null,
  speed: null,
  example: null,
  note: null,
};

export function flatOrder({ audience, avoid, ...rest }: MakeOrder): FlatOrder {
  return { ...rest, who: audience.who, knows: audience.knows, avoid: avoid ?? [] };
}

const filled = (text: string | null): string | null => (text === null || text.trim() === "" ? null : text);

/** 空の字は配る側が断るので、おまかせにして送る */
export function wireOrder({ who, knows, ...rest }: FlatOrder): MakeOrder {
  return {
    ...rest,
    audience: { who: filled(who), knows: knows === null ? null : [...knows] },
    message: filled(rest.message),
    avoid: [...rest.avoid],
    title: filled(rest.title),
    example: filled(rest.example),
    note: filled(rest.note),
  };
}

/** 新設: 初めの値を決める材料。last は直前の注文とその PR（流用しない: PullDetail は注文を持たない） */
export type OrderSeed = {
  readonly repo: string;
  readonly number: number;
  readonly summary: string;
  readonly last: { readonly repo: string; readonly number: number; readonly order: MakeOrder } | null;
};

export const MESSAGE_LIMIT = 60;
const length = (text: string): number => [...text].length;

/** 新設: 欄1つの初めの値と出どころ（流用しない） */
type Start = { readonly value: FlatOrder; readonly origins: Readonly<Record<OrderField, Origin>> };

const originsOf = (of: (field: OrderField) => Origin): Start["origins"] => ({
  who: of("who"),
  knows: of("knows"),
  message: of("message"),
  include: of("include"),
  avoid: of("avoid"),
  title: of("title"),
  voice: of("voice"),
  speed: of("speed"),
  example: of("example"),
  note: of("note"),
});

/** 同じ PR は直前の注文の全部、別の PR は人に付く欄だけを引き継ぐ */
export function startOf({ repo, number, summary, last }: OrderSeed): Start {
  const previous = last === null ? null : flatOrder(last.order);
  if (previous !== null && last?.repo === repo && last.number === number) {
    return { value: previous, origins: originsOf(() => "previous") };
  }
  const fromPull = summary !== "" && length(summary) <= MESSAGE_LIMIT;
  const carried =
    previous === null ? {} : { who: previous.who, knows: previous.knows, voice: previous.voice, speed: previous.speed };
  const origin = (field: OrderField): Origin => {
    if (field === "message" && fromPull) {
      return "pr";
    }
    return previous !== null && CARRIED.has(field) ? "previous" : "auto";
  };
  return { value: { ...AUTO, ...carried, message: fromPull ? summary : null }, origins: originsOf(origin) };
}

const isAuto = (value: FlatOrder[OrderField]): boolean =>
  value === null || (Array.isArray(value) && value.length === 0);

/** 直した欄は「決めた」、戻した欄は「おまかせ」 */
export function edited(start: Start, edits: OrderEdits): Start {
  const value = { ...start.value, ...edits };
  const origin = (field: OrderField): Origin => {
    if (!(field in edits)) {
      return start.origins[field];
    }
    return isAuto(value[field]) ? "auto" : "chosen";
  };
  return { value, origins: originsOf(origin) };
}

const WEIGHTIER = ["chosen", "previous", "pr"] as const;

/** 声の欄は声と速さで1行なので、片方を決めたら「決めた」、次に引き継いだ物の出どころを出す */
export function originOf(origins: (field: OrderField) => Origin, field: OrderField): Origin {
  const own = origins(field);
  if (field !== "voice") {
    return own;
  }
  const speed = origins("speed");
  return WEIGHTIER.find((origin) => own === origin || speed === origin) ?? "auto";
}

export type OrderFault =
  | { readonly field: "include"; readonly kind: "includeMany" }
  | { readonly field: "title"; readonly kind: "titleLength" | "titleSplit" }
  | { readonly field: "title" | "include"; readonly kind: "avoided"; readonly word: string }
  | { readonly field: "voice"; readonly kind: "voiceGone" };

export const INCLUDE_LIMIT = 3;
export const TITLE_MIN = 14;
export const TITLE_MAX = 24;
const TITLE_LINE = 14;

const ALNUM = /[A-Za-z0-9]/;
const NO_LINE_HEAD =
  /[\u3001\u3002\uff0c\uff0e,.\uff1f?\uff01!\u300d\u300f\uff09)\u3041\u3043\u3045\u3047\u3049\u3063\u3083\u3085\u3087\u30a1\u30a3\u30a5\u30a7\u30a9\u30c3\u30e3\u30e5\u30e7\u30fc\u30fb]/;
const NO_LINE_END = /[\u300c\u300e\uff08(]/;

/** wakarium の題の分け方と同じ。1行14字までの2行に、語の途中で切らずに分けられるか */
export function splittable(title: string): boolean {
  const chars = [...title];
  return chars.some((c, i) => {
    const before = chars[i - 1];
    if (before === undefined || i > TITLE_LINE || chars.length - i > TITLE_LINE) {
      return false;
    }
    return !(ALNUM.test(before) && ALNUM.test(c)) && !NO_LINE_HEAD.test(c) && !NO_LINE_END.test(before);
  });
}

const plain = (text: string): string => text.normalize("NFKC").toLowerCase();

/** 英数字で始まる・終わる言葉は、ほかの語の一部では当たりにしない（wakarium と同じ） */
function mentioned(text: string, word: string): boolean {
  const name = plain(word);
  const before = /^[a-z0-9]/.test(name) ? "(?<![a-z0-9])" : "";
  const after = /[a-z0-9]$/.test(name) ? "(?![a-z0-9])" : "";
  return new RegExp(before + name.replaceAll(/[.*+?^${}()|[\]\\]/g, "\\$&") + after).test(plain(text));
}

const avoidedIn = (field: "title" | "include", text: string, avoid: readonly string[]): OrderFault[] =>
  avoid.filter((word) => word.trim() !== "" && mentioned(text, word)).map((word) => ({ field, kind: "avoided", word }));

function titleFaults(title: string): OrderFault[] {
  if (length(title) < TITLE_MIN || length(title) > TITLE_MAX) {
    return [{ field: "title", kind: "titleLength" }];
  }
  return splittable(title) ? [] : [{ field: "title", kind: "titleSplit" }];
}

/** 声の一覧がまだ無いときは、選んだ声があるかを判断しない */
function voiceFaults(voice: FlatOrder["voice"], voices: readonly MakeVoice[]): OrderFault[] {
  const gone =
    voice !== null &&
    voices.length > 0 &&
    !voices.some((one) => one.speaker === voice.speaker && one.name === voice.name);
  return gone ? [{ field: "voice", kind: "voiceGone" }] : [];
}

/** 頼む前に分かる無理。直るまで頼めない */
export function orderFaults(order: FlatOrder, voices: readonly MakeVoice[]): readonly OrderFault[] {
  const { include, avoid, voice } = order;
  const title = filled(order.title);
  const items = include ?? [];
  const many: OrderFault[] = items.length > INCLUDE_LIMIT ? [{ field: "include", kind: "includeMany" }] : [];
  return [
    ...many,
    ...(title === null ? [] : [...titleFaults(title), ...avoidedIn("title", title, avoid)]),
    ...items.flatMap((item) => avoidedIn("include", item.text, avoid)),
    ...voiceFaults(voice, voices),
  ];
}

/** 新設: 注文の窓の欄1つ（流用しない） */
export type OrderRow = {
  readonly field: OrderField;
  readonly value: FlatOrder[OrderField];
  readonly origin: Origin;
  readonly faults: readonly OrderFault[];
};

export function orderRows(start: Start, faults: readonly OrderFault[]): readonly OrderRow[] {
  return FIELDS.map((field) => ({
    field,
    value: start.value[field],
    origin: start.origins[field],
    faults: faults.filter((fault) => fault.field === field),
  }));
}

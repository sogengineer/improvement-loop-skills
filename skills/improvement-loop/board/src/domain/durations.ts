const MINUTE = 60_000;
const HOUR_MINUTES = 60;
const DAY_MS = 24 * HOUR_MINUTES * MINUTE;
const TOKEN_UNIT = 10_000;

const pad = (n: number): string => String(n).padStart(2, "0");

/** 時刻は、時計の口から受けた時差で「09:12」にする（同じ入力なら同じ字） */
export function formatClock(ms: number, offsetMinutes: number): string {
  const local = new Date(ms + offsetMinutes * MINUTE);
  return `${pad(local.getUTCHours())}:${pad(local.getUTCMinutes())}`;
}

/** 日付は時計の時差で「12/27」にする */
export function formatDay(ms: number, offsetMinutes: number): string {
  const local = new Date(ms + offsetMinutes * MINUTE);
  return `${String(local.getUTCMonth() + 1)}/${String(local.getUTCDate())}`;
}

/** 新設: 出来事の日時を言葉にする前の形。今日と昨日は日付を持たない（流用しない: 単位の日本語は ui-labels が持つ） */
export type Moment =
  | { readonly kind: "today" | "yesterday"; readonly clock: string }
  | { readonly kind: "date" | "older"; readonly date: string; readonly clock: string };

/** 日の境目は時計の時差で決める */
export function momentOf(ms: number, now: number, offsetMinutes: number): Moment {
  const local = (at: number): number => at + offsetMinutes * MINUTE;
  const clock = formatClock(ms, offsetMinutes);
  const days = Math.floor(local(now) / DAY_MS) - Math.floor(local(ms) / DAY_MS);
  if (days === 0 || days === 1) {
    return { kind: days === 0 ? "today" : "yesterday", clock };
  }
  const year = new Date(local(ms)).getUTCFullYear();
  const day = formatDay(ms, offsetMinutes);
  return year === new Date(local(now)).getUTCFullYear()
    ? { kind: "date", date: day, clock }
    : { kind: "older", date: `${String(year)}/${day}`, clock };
}

/** 新設: 長さを言葉にする前の形。分か、丸めた時間（流用しない: 単位の日本語は ui-labels が持つ） */
export type Span = { readonly unit: "minutes" | "hours"; readonly count: number };

/** 1時間未満は分、それより長ければ丸めた時間 */
export function spanOf(minutes: number): Span {
  return minutes < HOUR_MINUTES
    ? { unit: "minutes", count: Math.max(0, Math.round(minutes)) }
    : { unit: "hours", count: Math.round(minutes / HOUR_MINUTES) };
}

/** トークンは1万の単位で数える */
export function tenThousands(tokens: number): number {
  return Math.round(tokens / TOKEN_UNIT);
}

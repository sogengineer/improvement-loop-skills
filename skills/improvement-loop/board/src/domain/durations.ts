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

/** 新設: 日付を言葉にする前の形（流用しない: 並びと月の名は言語ごとに替わる） */
export type Day = { readonly year: number; readonly month: number; readonly day: number };

/** 日付は時計の時差で決める */
export function dayOf(ms: number, offsetMinutes: number): Day {
  const local = new Date(ms + offsetMinutes * MINUTE);
  return { year: local.getUTCFullYear(), month: local.getUTCMonth() + 1, day: local.getUTCDate() };
}

/** 新設: 出来事の日時を言葉にする前の形。今日と昨日は日付を持たない（流用しない: 単位と日付の言葉は言葉の表が持つ） */
export type Moment =
  | { readonly kind: "today" | "yesterday"; readonly clock: string }
  | { readonly kind: "date" | "older"; readonly day: Day; readonly clock: string };

/** 日の境目は時計の時差で決める */
export function momentOf(ms: number, now: number, offsetMinutes: number): Moment {
  const local = (at: number): number => at + offsetMinutes * MINUTE;
  const clock = formatClock(ms, offsetMinutes);
  const days = Math.floor(local(now) / DAY_MS) - Math.floor(local(ms) / DAY_MS);
  if (days === 0 || days === 1) {
    return { kind: days === 0 ? "today" : "yesterday", clock };
  }
  const day = dayOf(ms, offsetMinutes);
  return { kind: day.year === dayOf(now, offsetMinutes).year ? "date" : "older", day, clock };
}

/** 新設: 長さを言葉にする前の形。分か、丸めた時間（流用しない: 単位の言葉は言葉の表が持つ） */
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

export function later(tick: () => void): number {
  return setTimeout(tick, 4000);
}

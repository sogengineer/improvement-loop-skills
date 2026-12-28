export function start(tick: () => void): number {
  return setInterval(tick, 4000);
}

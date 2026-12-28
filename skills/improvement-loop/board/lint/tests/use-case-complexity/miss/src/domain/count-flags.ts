export function countFlags(flags: readonly boolean[]): number {
  let count = 0;
  if (flags[0]) {
    count += 1;
  }
  if (flags[1]) {
    count += 1;
  }
  if (flags[2]) {
    count += 1;
  }
  if (flags[3]) {
    count += 1;
  }
  if (flags[4]) {
    count += 1;
  }
  if (flags[5]) {
    count += 1;
  }
  return count;
}

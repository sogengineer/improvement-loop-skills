declare class FreeText {
  private constructor();
}

export function line(why: FreeText): string {
  return `why: ${why}`;
}

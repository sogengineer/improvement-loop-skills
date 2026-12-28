declare function readBoard(): Promise<unknown>;

export function poll(): void {
  readBoard();
}

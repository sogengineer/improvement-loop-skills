declare function readBoard(): Promise<unknown>;

export async function poll(): Promise<void> {
  await readBoard();
}

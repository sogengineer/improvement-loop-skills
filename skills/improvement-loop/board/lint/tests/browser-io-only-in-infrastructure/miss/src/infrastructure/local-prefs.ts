export function readClosed(): string | null {
  try {
    return localStorage.getItem("rounds");
  } catch {
    return null;
  }
}

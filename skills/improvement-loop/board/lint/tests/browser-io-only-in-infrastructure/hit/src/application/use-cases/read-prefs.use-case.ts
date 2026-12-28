export function closed(): boolean {
  return localStorage.getItem("rounds") === "closed";
}

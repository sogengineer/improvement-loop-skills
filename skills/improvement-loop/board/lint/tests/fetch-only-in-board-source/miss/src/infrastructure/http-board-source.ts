export async function readBoard(): Promise<unknown> {
  const res = await fetch("board.json", { cache: "no-store" });
  return (await res.json()) as unknown;
}

export async function sendAnswer(body: string): Promise<number> {
  const res = await fetch("answer", { method: "POST", cache: "no-store", body });
  return res.status;
}

export async function openLink(body: string): Promise<number> {
  const res = await fetch("open", { method: "POST", cache: "no-store", body });
  return res.status;
}

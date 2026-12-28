export async function other(): Promise<unknown> {
  return (await fetch("/other.json")).json();
}

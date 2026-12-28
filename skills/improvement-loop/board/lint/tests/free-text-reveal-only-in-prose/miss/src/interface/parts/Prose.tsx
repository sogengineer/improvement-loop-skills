import type { FreeText } from "@/contract/free-text";

export function Prose({ value }: { value: FreeText }): React.ReactNode {
  return <p>{value.reveal()}</p>;
}

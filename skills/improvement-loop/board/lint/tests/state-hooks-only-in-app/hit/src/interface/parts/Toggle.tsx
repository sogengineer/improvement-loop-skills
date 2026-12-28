import { useState } from "react";

export function Toggle(): boolean {
  const [open] = useState(false);
  return open;
}

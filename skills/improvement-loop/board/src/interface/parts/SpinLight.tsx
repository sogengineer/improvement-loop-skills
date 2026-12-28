import type { ReactNode } from "react";

/** 回る光を出せる唯一の部品。光らせるかは lit で受け、自分では決めない */
export function SpinLight({
  lit,
  block = false,
  children,
}: {
  readonly lit: boolean;
  readonly block?: boolean;
  readonly children: ReactNode;
}): ReactNode {
  return (
    <span className={block ? "lb-light lb-light-block" : "lb-light"} data-light={lit ? "on" : undefined}>
      {children}
    </span>
  );
}

export function Cond({ on }: { on: boolean }): React.ReactNode {
  return <rect stroke={on ? "currentColor" : "none"} />;
}

export function SpinLight({ lit }: { lit: boolean }): React.ReactNode {
  return <span data-light={lit ? "on" : "off"} />;
}

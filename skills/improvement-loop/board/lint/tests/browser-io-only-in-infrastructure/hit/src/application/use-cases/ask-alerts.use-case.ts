export function canAsk(): boolean {
  return Notification.permission === "default";
}

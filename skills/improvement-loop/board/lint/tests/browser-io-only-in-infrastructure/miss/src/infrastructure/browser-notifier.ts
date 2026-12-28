export function allowed(): boolean {
  return Notification.permission === "granted";
}

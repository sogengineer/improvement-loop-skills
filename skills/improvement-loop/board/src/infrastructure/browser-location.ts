import type { Location } from "@/application/ports/location.port";

export const browserLocation: Location = {
  read: () => window.location.hash,
  push: (hash) => {
    if (hash !== window.location.hash) {
      window.location.hash = hash;
    }
  },
  reload: () => {
    window.location.reload();
  },
  visible: () => document.visibilityState === "visible",
  onChange: (listener) => {
    const handle = (): void => {
      listener(window.location.hash);
    };
    window.addEventListener("hashchange", handle);
    return () => {
      window.removeEventListener("hashchange", handle);
    };
  },
  onEscape: (listener) => {
    /** 確認の窓の中の Esc は窓だけを閉じ、変換中の Esc は引き出しを閉じない */
    const handle = (e: KeyboardEvent): void => {
      const inAlert = e.target instanceof Element && e.target.closest('[role="alertdialog"]') !== null;
      if (e.key === "Escape" && !e.isComposing && !inAlert) {
        listener();
      }
    };
    document.addEventListener("keydown", handle, true);
    return () => {
      document.removeEventListener("keydown", handle, true);
    };
  },
};

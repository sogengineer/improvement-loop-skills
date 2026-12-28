import { embedded } from "./app-window";

const MIDDLE_BUTTON = 1;
const PROTOCOLS: ReadonlySet<string> = new Set(["http:", "https:"]);

/** 新しいタブで開くはずだった外の行き先。ほかの押しは null で、既定の動きに任せる */
function outsideUrl(event: MouseEvent): string | null {
  const link = event.target instanceof Element ? event.target.closest("a[href]") : null;
  const outside = link instanceof HTMLAnchorElement && link.target === "_blank" && PROTOCOLS.has(link.protocol);
  return outside ? link.href : null;
}

/** アプリの窓は押しても新しい窓を開けないので、アプリの中だけ行き先を open に渡す。返りは外す口 */
export function followOutsideLinks(open: (url: string) => Promise<void>): () => void {
  if (!embedded()) {
    return () => undefined;
  }
  const follow = (event: MouseEvent): void => {
    const pressed = event.type === "click" || event.button === MIDDLE_BUTTON;
    const url = pressed && !event.defaultPrevented ? outsideUrl(event) : null;
    if (url !== null) {
      event.preventDefault();
      open(url).catch(reportError);
    }
  };
  document.addEventListener("click", follow);
  document.addEventListener("auxclick", follow);
  return () => {
    document.removeEventListener("click", follow);
    document.removeEventListener("auxclick", follow);
  };
}

const HOST_META = 'meta[name="loop-board-host"]';

/** アプリの窓に配った index.html にだけ、配る側がこの meta を入れる */
export function embedded(): boolean {
  return document.querySelector(HOST_META)?.getAttribute("content") === "app";
}

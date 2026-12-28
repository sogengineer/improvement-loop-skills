/** 画面を描く根の要素。index.html に無ければ足す（document を読むのは infrastructure だけ） */
export function appRoot(): HTMLElement {
  const found = document.getElementById("root");
  if (found !== null) {
    return found;
  }
  const created = document.createElement("div");
  created.id = "root";
  document.body.append(created);
  return created;
}

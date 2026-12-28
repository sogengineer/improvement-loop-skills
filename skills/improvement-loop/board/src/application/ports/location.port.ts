/** 新設: URL のハッシュと Esc の口。画面の位置を URL に置き、戻る操作で同じ画面に戻すため（流用しない） */
export type Location = {
  readonly read: () => string;
  readonly push: (hash: string) => void;
  readonly reload: () => void;
  readonly visible: () => boolean;
  readonly onChange: (listener: (hash: string) => void) => () => void;
  readonly onEscape: (listener: () => void) => () => void;
};

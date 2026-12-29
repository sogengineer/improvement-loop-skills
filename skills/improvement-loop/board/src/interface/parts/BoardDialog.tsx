import { Dialog } from "@astryxdesign/core/Dialog";
import type { ComponentProps, ReactNode } from "react";
import { WindowLanguage } from "@/interface/parts/LanguageSwitch";

/** 確認の窓は全部これで作る。部品の Dialog を直に使うと、開いたまま言語を替えられない */
export function BoardDialog({ children, ...props }: ComponentProps<typeof Dialog>): ReactNode {
  return (
    <Dialog {...props}>
      {props.isOpen && (
        <div className="lb-window-language">
          <WindowLanguage />
        </div>
      )}
      {children}
    </Dialog>
  );
}

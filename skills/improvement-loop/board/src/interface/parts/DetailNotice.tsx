import type { ReactNode } from "react";
import type { LoadKind } from "@/domain/poll-plan";
import { useCopy } from "@/interface/app/CopyContext";
import { FAILED_ICON } from "@/interface/copy/ui-icons";
import { Loading } from "@/interface/parts/LoadNotice";
import { StatusMark } from "@/interface/parts/StatusMark";

/** 開いた要求の中身を描けないときの知らせ。周りの題や操作は使えるので、読めない訳だけをその所に出す */
export function DetailNotice({ load }: { readonly load: LoadKind }): ReactNode {
  const { loadMessage } = useCopy();
  return load === "loading" || load === "ok" ? (
    <Loading />
  ) : (
    <div role="status">
      <StatusMark tone="stopped" icon={FAILED_ICON}>
        {loadMessage(load)}
      </StatusMark>
    </div>
  );
}

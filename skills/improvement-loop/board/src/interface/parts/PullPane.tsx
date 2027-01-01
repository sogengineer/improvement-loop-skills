import { Button } from "@astryxdesign/core/Button";
import { Icon } from "@astryxdesign/core/Icon";
import { Link } from "@astryxdesign/core/Link";
import { type ReactNode, useId, useRef } from "react";
import type { MakeBoard } from "@/domain/make";
import type { PrView, PullView } from "@/domain/views/pull.view";
import { useCopy } from "@/interface/app/CopyContext";
import { GITHUB_ICON, OFFLINE_ICON, PREV_ICON } from "@/interface/copy/ui-icons";
import { DetailNotice } from "@/interface/parts/DetailNotice";
import { type MakeMoves, MakePanel } from "@/interface/parts/MakePanel";
import { PrBody } from "@/interface/parts/PrBody";
import { Prose } from "@/interface/parts/Prose";
import { type PullActionsProps, PullFoot, PullTools } from "@/interface/parts/PullActions";
import { PullFactList } from "@/interface/parts/PullFactList";
import { PullChip } from "@/interface/parts/StateChip";
import { StatusMark } from "@/interface/parts/StatusMark";
import { TextList } from "@/interface/parts/TextList";
import { VideoActions, type VideoActionsProps } from "@/interface/parts/VideoActions";

/** 新設: 中身のボタンから出る操作と、選択の欄が出ているか（流用しない） */
type PaneMoves = Pick<PullActionsProps, "picking" | "onChange" | "onAsk" | "onSolve"> &
  Pick<VideoActionsProps, "onVideo" | "onVideoScreen">;

/** 新設: 解説動画を作る欄に要る、描く間の値（流用しない） */
type Making = { readonly make: MakeBoard; readonly makeMoves: MakeMoves };

const prKey = ({ repo, number }: { readonly repo: string | null; readonly number: number }): string =>
  `${String(repo)}#${String(number)}`;

function InnerLink({ href, children }: { readonly href: string; readonly children: string }): ReactNode {
  return (
    <Link className="lb-stop-link" href={href} type="inherit" color="inherit" hasUnderline>
      {children}
    </Link>
  );
}

/** 番号と URL は記録の物を使い、GitHub に聞けなくても開けるようにする */
function GitHubButtons({ links }: Pick<PullView, "links">): ReactNode {
  const { gitHubText, UI } = useCopy();
  return links.map((link) =>
    link.url === null ? null : (
      <Button
        key={prKey(link)}
        className="lb-outline"
        size="lg"
        label={`${gitHubText(link.repo, link.number, links.length === 1)}${UI.newTab}`}
        icon={<Icon icon={GITHUB_ICON} size="sm" />}
        href={link.url}
        target="_blank"
        rel="noopener noreferrer"
      >
        {gitHubText(link.repo, link.number, links.length === 1)}
      </Button>
    ),
  );
}

function Head({
  view,
  why,
  onChange,
}: Pick<PaneMoves, "onChange"> & { readonly view: PullView; readonly why: string }): ReactNode {
  const { pullPlaceText, pullsName, UI } = useCopy();
  const name = pullsName(view.links.map((link) => link.number));
  return (
    <header className="lb-pull-head">
      <div className="lb-pull-line">
        {name !== null && <span>{name}</span>}
        <PullChip state={view.state} />
        <span className="lb-sup">{pullPlaceText(view.place)}</span>
      </div>
      <div aria-live="polite">
        <h2 key={view.key} tabIndex={-1}>
          <Prose text={view.title} />
        </h2>
      </div>
      <PullTools acts={view.acts} why={why} onChange={onChange}>
        <GitHubButtons links={view.links} />
        {view.state !== "going" && <Button className="lb-outline" size="lg" label={UI.seeSteps} href={view.progress} />}
      </PullTools>
    </header>
  );
}

function Why({ why }: Pick<PullView, "why">): ReactNode {
  const { UI } = useCopy();
  if (why.kind === "ok" && why.items.length === 0) {
    return null;
  }
  return (
    <section className="lb-sec">
      <h3>{UI.summary}</h3>
      {why.kind === "waiting" && <DetailNotice load={why.load} />}
      {why.kind === "ok" &&
        (why.items.length === 1 ? (
          why.items.map((text) => <Prose key={UI.summary} text={text} />)
        ) : (
          <TextList items={why.items} whole />
        ))}
    </section>
  );
}

/** 番号は入れる順なので、これからマージする要求だけに付ける */
function RepoList({ items, inOrder }: { readonly items: readonly PrView[]; readonly inOrder: boolean }): ReactNode {
  const { repoPrText, UI } = useCopy();
  const rows = items.map((item) => (
    <li key={prKey(item)}>
      <span>
        <span className="lb-pull-repo">{repoPrText(item)}</span> <Prose text={item.title} display="inline" />
      </span>
    </li>
  ));
  return (
    <section className="lb-sec">
      <h3>{inOrder ? UI.byRepoInOrder : UI.byRepo}</h3>
      {inOrder ? <ol className="lb-numbered">{rows}</ol> : <ul className="lb-pull-repos">{rows}</ul>}
    </section>
  );
}

function Body({ item, top }: { readonly item: PrView; readonly top: 4 | 5 }): ReactNode {
  const { UI } = useCopy();
  return item.body.length === 0 ? <p>{UI.noBody}</p> : <PrBody parts={item.body} url={item.url} top={top} />;
}

/** またがる要求では、どのリポジトリの本文かを小見出しで分け、本文の見出しをその下の深さにする */
function Bodies({ items }: { readonly items: readonly PrView[] }): ReactNode {
  const { repoPrText, UI } = useCopy();
  return (
    <section className="lb-pull-body">
      <h3>{UI.pullBody}</h3>
      {items.length === 1
        ? items.map((item) => <Body key={prKey(item)} item={item} top={4} />)
        : items.map((item) => (
            <div className="lb-pull-one" key={prKey(item)}>
              <h4>{repoPrText(item)}</h4>
              <Body item={item} top={5} />
            </div>
          ))}
    </section>
  );
}

function Pulls({ pulls, acts }: Pick<PullView, "pulls" | "acts">): ReactNode {
  const { UI } = useCopy();
  if (pulls.kind === "waiting" && pulls.load === "loading") {
    return (
      <p className="lb-sup" role="status">
        {UI.askingGitHub}
      </p>
    );
  }
  const items = pulls.kind === "ok" ? pulls.items : [];
  return (
    <>
      {(pulls.kind === "waiting" || pulls.unknown) && (
        <div role="status">
          <StatusMark tone="mute" icon={OFFLINE_ICON}>
            {UI.noGitHub}
          </StatusMark>
        </div>
      )}
      {items.length > 1 && <RepoList items={items} inOrder={acts !== null} />}
      {items.length > 0 && <Bodies items={items} />}
    </>
  );
}

type VideoProps = Pick<VideoActionsProps, "onVideo" | "onVideoScreen"> & Making & { readonly view: PullView };

/** 作る欄があれば、手元の MP4 を付ける操作もその中に入れる */
function Video({ view, make, makeMoves, onVideo, onVideoScreen }: VideoProps): ReactNode {
  const actions = view.video !== null && (
    <VideoActions view={view.video} onVideo={onVideo} onVideoScreen={onVideoScreen} embedded={view.make !== null} />
  );
  if (view.make === null) {
    return actions;
  }
  return (
    <MakePanel
      view={view.make}
      make={make}
      video={view.video}
      moves={makeMoves}
      onVideo={onVideo}
      onVideoScreen={onVideoScreen}
    >
      {actions}
    </MakePanel>
  );
}

function Contents(props: VideoProps): ReactNode {
  const { view } = props;
  const { UI } = useCopy();
  return (
    <>
      <Why why={view.why} />
      <PullFactList view={view} />
      <Video {...props} />
      {view.state === "going" && (
        <div>
          <p>{UI.going}</p>
          <InnerLink href={view.progress}>{UI.seeProgress}</InnerLink>
        </div>
      )}
      {view.links.length > 0 && <Pulls pulls={view.pulls} acts={view.acts} />}
    </>
  );
}

/** 選んだ要求の中身。読み直しでは動かさず、別の要求へ替わったときだけ先頭へ戻す。list は一覧へ戻る先 */
export function PullPane({
  view,
  list,
  make,
  makeMoves,
  ...moves
}: PaneMoves & Making & { readonly view: PullView | null; readonly list: string }): ReactNode {
  const { UI } = useCopy();
  const why = useId();
  const key = view?.key ?? "";
  const shown = useRef(key);
  const follow = (pane: HTMLElement | null): void => {
    if (pane !== null && shown.current !== key) {
      shown.current = key;
      pane.scrollTop = 0;
    }
  };
  return (
    <div className="lb-pull" ref={follow}>
      <Link className="lb-pull-back" href={list} type="inherit" color="inherit" hasUnderline>
        <span className="lb-pull-back-line">
          <Icon icon={PREV_ICON} size="sm" />
          {UI.toList}
        </span>
      </Link>
      {view === null ? (
        <h2 tabIndex={-1}>{UI.itemMissing}</h2>
      ) : (
        <>
          <Head view={view} why={why} onChange={moves.onChange} />
          <Contents
            key={view.key}
            view={view}
            make={make}
            makeMoves={makeMoves}
            onVideo={moves.onVideo}
            onVideoScreen={moves.onVideoScreen}
          />
          <PullFoot
            acts={view.acts}
            solve={view.solve}
            why={why}
            picking={moves.picking}
            onChange={moves.onChange}
            onAsk={moves.onAsk}
            onSolve={moves.onSolve}
          />
        </>
      )}
    </div>
  );
}

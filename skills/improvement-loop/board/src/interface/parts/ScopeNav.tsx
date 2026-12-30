import { Badge } from "@astryxdesign/core/Badge";
import { Button } from "@astryxdesign/core/Button";
import { Collapsible } from "@astryxdesign/core/Collapsible";
import { Icon } from "@astryxdesign/core/Icon";
import { Link } from "@astryxdesign/core/Link";
import type { ReactNode } from "react";
import type { Language } from "@/domain/language";
import type { NavLoop, NavProject, NavView } from "@/domain/views/nav.view";
import { useCopy } from "@/interface/app/CopyContext";
import { FOLDED_ICON, UNFOLDED_ICON } from "@/interface/copy/ui-icons";
import { LanguageSwitch, OtherLanguage } from "@/interface/parts/LanguageSwitch";

/** 新設: 左の一覧から出る操作の組（流用しない） */
export type NavMoves = {
  readonly onOpen: (open: boolean) => void;
  readonly onPick: (href: string) => void;
  readonly onFold: (project: string, closed: boolean) => void;
  readonly onLanguage: (language: Language) => void;
};

function Turns({ count }: { readonly count: number }): ReactNode {
  const { turnsBadge } = useCopy();
  return count === 0 ? null : <Badge className="lb-chip" variant="yellow" label={turnsBadge(count)} />;
}

function NavLink({
  href,
  selected,
  onPick,
  children,
}: {
  readonly href: string;
  readonly selected: boolean;
  readonly onPick: NavMoves["onPick"];
  readonly children: ReactNode;
}): ReactNode {
  return (
    <Link
      className="lb-nav-link"
      href={href}
      type="inherit"
      color="inherit"
      display="block"
      aria-current={selected ? "page" : undefined}
      onClick={() => {
        onPick(href);
      }}
    >
      {children}
    </Link>
  );
}

function LoopRow({ loop, onPick }: { readonly loop: NavLoop; readonly onPick: NavMoves["onPick"] }): ReactNode {
  const { loopTitleText, navLineText } = useCopy();
  return (
    <li>
      <NavLink href={loop.href} selected={loop.selected} onPick={onPick}>
        <span className="lb-nav-line">
          <span className="lb-nav-name">{loopTitleText(loop.title)}</span>
          <Turns count={loop.turns} />
        </span>
        {loop.repo !== null && <span className="lb-nav-note">{loop.repo}</span>}
        <span className="lb-nav-note">{navLineText(loop.round, loop.status)}</span>
      </NavLink>
    </li>
  );
}

function Rows({
  loops,
  onPick,
}: {
  readonly loops: readonly NavLoop[];
  readonly onPick: NavMoves["onPick"];
}): ReactNode {
  return (
    <ul className="lb-nav-loops">
      {loops.map((loop) => (
        <LoopRow key={loop.key} loop={loop} onPick={onPick} />
      ))}
    </ul>
  );
}

/** 選んでいるループが中にあるときだけ、開いて始める */
function Past({ past, onPick }: Pick<NavProject, "past"> & Pick<NavMoves, "onPick">): ReactNode {
  const { pastText } = useCopy();
  return past.loops.length === 0 ? null : (
    <div className="lb-nav-past">
      <Collapsible
        defaultIsOpen={past.selected}
        trigger={
          <span className="lb-nav-line lb-nav-past-head">
            <span className="lb-nav-name">{pastText(past.loops.length)}</span>
            <Turns count={past.turns} />
          </span>
        }
      >
        <Rows loops={past.loops} onPick={onPick} />
      </Collapsible>
    </div>
  );
}

function Project({ project, moves }: { readonly project: NavProject; readonly moves: NavMoves }): ReactNode {
  const { foldLabel } = useCopy();
  const { id, name, open } = project;
  return (
    <li>
      <div className="lb-nav-project">
        <Button
          className="lb-nav-fold"
          variant="ghost"
          size="lg"
          isIconOnly
          label={foldLabel(name, open)}
          icon={<Icon icon={open ? UNFOLDED_ICON : FOLDED_ICON} size="sm" />}
          aria-expanded={open}
          onClick={() => {
            moves.onFold(id, open);
          }}
        />
        <NavLink href={project.href} selected={project.selected} onPick={moves.onPick}>
          <span className="lb-nav-line">
            <span className="lb-nav-name">{name}</span>
            {!open && <Turns count={project.turns} />}
          </span>
        </NavLink>
      </div>
      {open && (
        <>
          <Rows loops={project.loops} onPick={moves.onPick} />
          <Past past={project.past} onPick={moves.onPick} />
        </>
      )}
    </li>
  );
}

/** 左の一覧。狭い幅では上の1行に畳み、その行のボタンで開く（広い幅では CSS がボタンを消し、一覧を出す） */
export function ScopeNav({
  view,
  open,
  title,
  turns,
  language,
  moves,
}: {
  readonly view: NavView;
  readonly open: boolean;
  readonly title: string;
  readonly turns: number;
  readonly language: Language;
  readonly moves: NavMoves;
}): ReactNode {
  const { countText, navToggleLabel, UI } = useCopy();
  const { all, projects } = view;
  return (
    <nav className="lb-nav" aria-label={UI.nav}>
      <div className="lb-nav-top">
        <Button
          className="lb-nav-toggle"
          variant="ghost"
          size="lg"
          width="100%"
          label={navToggleLabel(title, turns)}
          icon={<Icon icon={open ? UNFOLDED_ICON : FOLDED_ICON} size="sm" />}
          aria-expanded={open}
          onClick={() => {
            moves.onOpen(!open);
          }}
        >
          <span className="lb-nav-line">
            <span className="lb-nav-name">{title}</span>
            <Turns count={turns} />
          </span>
        </Button>
        <OtherLanguage language={language} onChoose={moves.onLanguage} />
      </div>
      <div className="lb-nav-list" data-open={open}>
        <div className="lb-nav-scroll">
          <p className="lb-brand">{UI.brand}</p>
          <NavLink href={all.href} selected={all.selected} onPick={moves.onPick}>
            <span className="lb-nav-line">
              <span className="lb-nav-name">{UI.allProjects}</span>
              <span className="lb-nav-note">{countText(all.count)}</span>
            </span>
          </NavLink>
          <ul className="lb-nav-projects">
            {projects.map((project) => (
              <Project key={project.id} project={project} moves={moves} />
            ))}
          </ul>
        </div>
        <div className="lb-nav-language">
          <LanguageSwitch language={language} onChoose={moves.onLanguage} />
        </div>
      </div>
    </nav>
  );
}

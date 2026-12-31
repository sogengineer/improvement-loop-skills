import { type ReactNode, useEffect, useReducer, useRef, useState } from "react";
import { type ScreenState, screenReducer } from "@/application/screen-state";
import type { BoardSession } from "@/application/use-cases/board-session.use-case";
import type { Language } from "@/domain/language";
import type { MakeNote } from "@/domain/make";
import { detailKey } from "@/domain/open-detail";
import { formatRoute, type Item, keptView, type Route, viewOf } from "@/domain/route";
import { itemKey, type SendRequest } from "@/domain/sending";
import { targetKey } from "@/domain/steering";
import type { TalkState } from "@/domain/talk";
import { CopyProvider } from "@/interface/app/CopyContext";
import { copyOf } from "@/interface/copy/ui-copy";
import { LoopScreen } from "@/interface/screens/LoopScreen";
import { BoardLocale } from "@/interface/theme/BoardLocale";

const HEAD_TITLE = '.lb-head-title [aria-level="1"]';
const FORM_TITLE = ".lb-steer-form h2";
const TALK_INPUT = ".lb-talk-box [contenteditable]";

const alertText = (language: Language) => {
  const { UI, alertBodyOf } = copyOf(language);
  return { title: UI.alertTitle, body: alertBodyOf };
};

/** 新設: 1つ前に出していた画面。焦点の先を決めるために比べる（流用しない） */
type Placed = { readonly url: string; readonly view: Route["view"] };

/** 新設: 会話の操作の前の様子。from は、押した物が消える操作なら null、返事なら焦点のあった物（流用しない） */
type Left = { readonly talk: TalkState; readonly from: Element | null };

/** 焦点の先が、画面の移りで隠れたか消えたか。隠れた要素に残る間もあるので、箱があるかで見る */
function isLost({ activeElement, body }: Document): boolean {
  return activeElement === null || activeElement === body || activeElement.getClientRects().length === 0;
}

/** 完了の画面の移りで焦点の先が無くなったら、開いた中身の題か、left で開いていた行へ移す */
function followDone({ ownerDocument }: Element, opened: boolean, left: string): void {
  if (!isLost(ownerDocument)) {
    return;
  }
  const target = opened
    ? ownerDocument.querySelector<HTMLElement>(".lb-pull h2")
    : [...ownerDocument.querySelectorAll<HTMLElement>(".lb-done-row")].find((a) => a.getAttribute("href") === left);
  target?.focus();
}

/** 焦点が残っているときは動かさない。書いている途中の欄から奪わないため */
function focusIfLost({ ownerDocument }: Element, target: string): void {
  if (isLost(ownerDocument)) {
    ownerDocument.querySelector<HTMLElement>(target)?.focus();
  }
}

/** 下書きの見出しを窓の上まで送ってから移す。焦点の移りに任せると、窓の下の端で止まる */
function showDraft(title: Element | null): void {
  const target = title?.ownerDocument.querySelector<HTMLElement>(FORM_TITLE);
  target?.scrollIntoView({ block: "start" });
  target?.focus({ preventScroll: true });
}

/** 画面の移りの後の焦点。追加の指定の出入りは題へ、次の周へ替えるボタンが消えたら下書きの見出しへ */
function followPlace(title: Element, from: Placed, { view, item }: Route, switched: boolean): void {
  if (from.view !== view && (from.view === "steer" || view === "steer")) {
    focusIfLost(title, HEAD_TITLE);
  } else if (view === "done") {
    followDone(title, item !== null, from.url);
  } else if (switched) {
    focusIfLost(title, FORM_TITLE);
  }
}

/** 開いている窓を閉じた後に、焦点の先が無ければ移す所。窓が無ければ null */
function heldBy({ solving, ask, canceling }: ScreenState): string | null {
  if (solving !== null) {
    return ".lb-pull h2";
  }
  if (ask !== null) {
    return ".lb-merge-note";
  }
  return canceling === null ? null : HEAD_TITLE;
}

/** 窓を閉じて焦点の先が無くなったら、決めた先へ移す。押した物が消えた場合も同じ */
function followWindow({ ownerDocument }: Element, opener: Element | null, target: string): void {
  if (opener?.isConnected === false || isLost(ownerDocument)) {
    ownerDocument.querySelector<HTMLElement>(target)?.focus();
  }
}

/** 閉じた足りない物の窓。知らせは次に送るまで残るので、閉じたことは画面の側で覚える */
function useNeedsSeen(): [MakeNote | null, (note: MakeNote) => void] {
  return useState<MakeNote | null>(null);
}

/** 画面の状態を持つ唯一の根。外との手順は session に任せ、ここは状態を回して描くだけ */
export function BoardRoot({ session }: { readonly session: BoardSession }): ReactNode {
  const [state, dispatch] = useReducer(screenReducer, undefined, session.opening);
  const [now, setNow] = useState(session.now);
  const [needsSeen, setNeedsSeen] = useNeedsSeen();
  const current = useRef(state);
  current.current = state;
  const title = useRef<HTMLHeadingElement>(null);
  const picked = useRef(false);

  useEffect(() => {
    session.keepDrafts(state.sending.drafts);
  }, [session, state.sending.drafts]);

  useEffect(() => {
    session.keepSteers(state.steering.drafts);
  }, [session, state.steering.drafts]);

  useEffect(() => {
    session.keepTalks(state.talk.talks);
  }, [session, state.talk.talks]);

  useEffect(() => {
    session.keepClosed(state.closed);
  }, [session, state.closed]);

  useEffect(() => session.start(dispatch, () => current.current, setNow, alertText), [session]);

  const opened = detailKey(state.detail);
  useEffect(() => {
    if (opened !== null && current.current.board !== null) {
      session.read(dispatch, current.current.detail);
    }
  }, [session, opened]);

  useEffect(() => {
    if (picked.current && !state.navOpen) {
      picked.current = false;
      title.current?.focus();
    }
  }, [state.navOpen]);

  const place = formatRoute(state.route);
  const placed = useRef<Placed>({ url: place, view: state.route.view });
  const switched = useRef(false);
  useEffect(() => {
    const from = placed.current;
    const { route } = current.current;
    placed.current = { url: place, view: route.view };
    if (from.url !== place && title.current !== null) {
      followPlace(title.current, from, route, switched.current);
    }
    switched.current = false;
  }, [place]);

  const added = state.route.view === "steer" ? state.steering.adds[targetKey(state.route.item)]?.kind : undefined;
  useEffect(() => {
    if ((added === "added" || added === "failed") && title.current !== null) {
      focusIfLost(title.current, FORM_TITLE);
    }
  }, [added]);

  const left = useRef<Left | null>(null);
  const leave = (from: Element | null): void => {
    left.current = { talk: current.current.talk, from };
  };
  useEffect(() => {
    const before = left.current;
    if (before === null || before.talk === state.talk) {
      return;
    }
    left.current = null;
    if (title.current !== null && before.from?.isConnected !== true) {
      focusIfLost(title.current, TALK_INPUT);
    }
  }, [state.talk]);

  const watched = state.pulls?.canMerge === true && state.detail?.pulls != null ? opened : null;
  useEffect(() => {
    const { detail } = current.current;
    if (watched !== null && detail !== null) {
      session.watchVideo(dispatch, detail.item);
    }
  }, [session, watched]);

  const solved = state.solving === null ? null : itemKey(state.solving.item);
  useEffect(() => {
    const { solving } = current.current;
    if (solved !== null && solving !== null) {
      session.readConflicts(dispatch, solving.item);
    }
  }, [session, solved]);

  const held = heldBy(state);
  const asked = useRef<Element | null>(null);
  const back = useRef<typeof held>(null);
  useEffect(() => {
    if (held !== null) {
      back.current = held;
      return;
    }
    const [target, opener] = [back.current, asked.current];
    back.current = null;
    asked.current = null;
    if (title.current !== null && target !== null) {
      followWindow(title.current, opener, target);
    }
  }, [held]);

  const openNav = (open: boolean): void => {
    picked.current = false;
    dispatch({ type: "navOpened", open });
  };
  /** 別の範囲なら、URL が替わったときに一覧が閉じる。同じ範囲は URL が替わらないので、ここで閉じる */
  const pick = (href: string): void => {
    const { navOpen, route } = current.current;
    picked.current = navOpen;
    if (navOpen && href === formatRoute({ scope: route.scope, item: null, ...viewOf(keptView(route.view)) })) {
      dispatch({ type: "navOpened", open: false });
    }
  };
  const send = (request: SendRequest, item: Item): void => {
    session.send(dispatch, item.loop, request, item);
  };
  const close = (): void => {
    session.go({ scope: current.current.route.scope, item: null });
  };
  const focusCard = (dialog: Element): void => {
    const { route, lastItem } = current.current;
    if (route.view === "steer") {
      focusIfLost(dialog, HEAD_TITLE);
    } else if (route.item === null && lastItem !== null) {
      const href = formatRoute({ scope: route.scope, item: lastItem });
      const find = (scope: string): HTMLElement | undefined =>
        [...dialog.ownerDocument.querySelectorAll<HTMLElement>(scope)].find((a) => a.getAttribute("href") === href);
      (find(".lb-card a") ?? find(".lb-main a"))?.focus();
    }
  };
  const markOpener = (): void => {
    asked.current = title.current?.ownerDocument.activeElement ?? null;
  };
  /** 書いた字を先に移す。後に移すと、替わった画面が一度空の欄で描かれる */
  const retarget = (item: Item): void => {
    const { scope, item: from } = current.current.route;
    dispatch({ type: "steerCarried", from, to: item });
    session.go({ scope, view: "steer", item });
  };

  const chooseLanguage = (language: Language): void => {
    session.chooseLanguage(dispatch, language);
  };

  return (
    <BoardLocale language={state.language}>
      <CopyProvider language={state.language} onChoose={chooseLanguage}>
        <LoopScreen
          state={state}
          now={now}
          offset={session.offsetMinutes()}
          titleRef={title}
          onAskAlerts={() => {
            session.askAlerts(dispatch);
          }}
          onReload={session.reload}
          nav={{
            onOpen: openNav,
            onPick: pick,
            onFold: (project, closed) => {
              dispatch({ type: "folded", project, closed });
            },
            onLanguage: chooseLanguage,
          }}
          onUnfold={(column) => {
            dispatch({ type: "unfolded", column });
          }}
          onLoopSend={(loop, request) => {
            session.send(dispatch, loop, request);
          }}
          done={{
            onSearch: (query) => {
              dispatch({ type: "searched", query });
            },
            onFilter: (filter) => {
              dispatch({ type: "filtered", filter });
            },
            onUnfold: (column) => {
              dispatch({ type: "unfolded", column });
            },
            onPick: (keys, on) => {
              dispatch({ type: "picked", keys, on });
            },
            onUnpick: () => {
              dispatch({ type: "picked", keys: current.current.picked, on: false });
            },
            onAsk: (rows) => {
              if (rows !== null) {
                markOpener();
              }
              dispatch({ type: "mergeAsked", rows });
            },
            onChange: (change) => {
              session.change(dispatch, change);
            },
            onSolve: (item) => {
              markOpener();
              dispatch({ type: "solveOpened", item });
            },
            onNoteClosed: (id) => {
              dispatch({ type: "noteClosed", id });
            },
            onVideo: (ask) => {
              session.video(dispatch, ask);
            },
            onVideoScreen: dispatch,
          }}
          make={{
            onMake: (ask) => {
              session.make(dispatch, ask);
            },
            onMakeScreen: dispatch,
            needsSeen,
            onNeedsSeen: setNeedsSeen,
          }}
          solve={{
            onClose: () => {
              dispatch({ type: "solveClosed" });
            },
            onTrusted: (resumes) => {
              dispatch({ type: "trusted", resumes });
            },
          }}
          steer={{
            onTarget: retarget,
            onRound: (item) => {
              switched.current = true;
              retarget(item);
            },
            onDraft: (key, draft) => {
              dispatch({ type: "steerDrafted", key, draft });
            },
            onAdd: (addition) => {
              session.add(dispatch, addition);
            },
            onTalkTyped: (key, input) => {
              dispatch({ type: "talkTyped", key, input });
            },
            onTalkSent: (ask) => {
              leave(null);
              session.talk((action) => {
                if (action.type === "talkReplied") {
                  leave(title.current?.ownerDocument.activeElement ?? null);
                }
                dispatch(action);
              }, ask);
            },
            onTalkStopped: (key) => {
              leave(null);
              session.stopTalk(dispatch, key);
            },
            onDraftSwapped: (key) => {
              dispatch({ type: "draftSwapped", key });
            },
            onTalkRenewed: (key) => {
              leave(null);
              dispatch({ type: "talkRenewed", key });
            },
            onDraftSeen: () => {
              showDraft(title.current);
            },
            onCancel: (queued) => {
              if (queued !== null) {
                markOpener();
              }
              dispatch({ type: "cancelAsked", queued });
            },
          }}
          onModes={(open) => {
            dispatch({ type: "modesOpened", open });
          }}
          drawer={{
            onClose: close,
            onClosed: focusCard,
            onDraft: (key, draft) => {
              dispatch({ type: "drafted", key, draft });
            },
            onSend: send,
            onConfirm: (turn) => {
              dispatch({ type: "confirm", turn });
            },
            onReload: session.reload,
          }}
        />
      </CopyProvider>
    </BoardLocale>
  );
}

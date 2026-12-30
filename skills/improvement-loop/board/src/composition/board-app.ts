import { createElement, type ReactElement } from "react";
import { boardSession } from "@/application/use-cases/board-session.use-case";
import { browserClock } from "@/infrastructure/browser-clock";
import { browserLocation } from "@/infrastructure/browser-location";
import { browserNotifier } from "@/infrastructure/browser-notifier";
import { appRoot } from "@/infrastructure/dom-root";
import {
  httpAnswerSink,
  httpBoardSource,
  httpChangeSink,
  httpSteerSink,
  httpTalkSink,
  openOutside,
} from "@/infrastructure/http-board-source";
import { localPrefs } from "@/infrastructure/local-prefs";
import { followOutsideLinks } from "@/infrastructure/outside-links";
import { spokenLanguage } from "@/infrastructure/spoken-language";
import { BoardRoot } from "@/interface/app/BoardRoot";

/** 実体を口に結ぶのはここだけ。テストは偽物の口で作った session を BoardRoot に直に渡す */
export function boardApp(): ReactElement {
  followOutsideLinks(openOutside);
  const session = boardSession({
    source: httpBoardSource,
    clock: browserClock,
    prefs: localPrefs,
    notifier: browserNotifier,
    urlHash: browserLocation,
    answers: httpAnswerSink,
    changes: httpChangeSink,
    steers: httpSteerSink,
    talks: httpTalkSink,
    language: spokenLanguage(localPrefs),
  });
  return createElement(BoardRoot, { session });
}

export const mountPoint = appRoot;

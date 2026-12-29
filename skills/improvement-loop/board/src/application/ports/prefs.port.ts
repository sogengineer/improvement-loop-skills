import type { Language } from "@/domain/language";
import type { Draft } from "@/domain/sending";
import type { SteerDraft } from "@/domain/steering";
import type { Talk } from "@/domain/talk";

/** 新設: 画面の手元に残す口。知らせた番の控え・書きかけの答えと追加の指定と会話・閉じたプロジェクト・選んだ言語。読み書きできなくても画面は描ける（流用しない） */
export type Prefs = {
  readonly readAlerted: (loop: string) => readonly string[];
  readonly writeAlerted: (loop: string, keys: readonly string[]) => void;
  readonly readDrafts: () => Readonly<Record<string, Draft>>;
  readonly writeDrafts: (drafts: Readonly<Record<string, Draft>>) => void;
  readonly readClosed: () => readonly string[];
  readonly writeClosed: (ids: readonly string[]) => void;
  readonly readSteers: () => Readonly<Record<string, SteerDraft>>;
  readonly writeSteers: (drafts: Readonly<Record<string, SteerDraft>>) => void;
  readonly readTalks: () => Readonly<Record<string, Talk>>;
  readonly writeTalks: (talks: Readonly<Record<string, Talk>>) => void;
  readonly readLanguage: () => Language | null;
  readonly writeLanguage: (language: Language) => void;
};

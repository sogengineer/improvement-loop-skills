import type { Clock } from "@/application/ports/clock.port";
import type { Location } from "@/application/ports/location.port";
import type { AlertText, Notifier } from "@/application/ports/notifier.port";
import type { Prefs } from "@/application/ports/prefs.port";
import type { PollOutcome } from "@/domain/poll-plan";
import { formatRoute } from "@/domain/route";
import { alertedAfter, alertTag, type Fresh, NO_TRACKER, turnArrivals } from "@/domain/turn-arrivals";

/** 新設: 通知の手順が使う口（流用しない） */
export type AlertPorts = {
  readonly notifier: Notifier;
  readonly prefs: Prefs;
  readonly urlHash: Location;
  readonly clock: Clock;
};

/** 知らせた番を控え、通知を1つ出す。押されたらそのループを開く */
function announce(ports: AlertPorts, text: AlertText, fresh: Fresh): void {
  ports.prefs.writeAlerted(fresh.loop, alertedAfter(ports.prefs.readAlerted(fresh.loop), fresh));
  const target = formatRoute({ scope: { kind: "loop", key: fresh.loop }, item: null });
  ports.notifier.show(
    { title: text.title, body: text.body(fresh.title, fresh.keys.length), tag: alertTag(fresh.loop, fresh.keys) },
    () => {
      ports.urlHash.push(target);
    },
  );
}

/** 読み直しの結果1回ずつを受け、新しい番があれば通知する。前に読めた番は描かないのでここが持つ */
export function turnWatcher(ports: AlertPorts, text: () => AlertText): (outcome: PollOutcome) => void {
  let tracker = NO_TRACKER;
  return (outcome) => {
    const step = turnArrivals(tracker, outcome, ports.prefs.readAlerted, ports.clock.offsetMinutes());
    tracker = step.tracker;
    if (ports.notifier.permission() !== "granted") {
      return;
    }
    for (const fresh of step.fresh) {
      announce(ports, text(), fresh);
    }
  };
}

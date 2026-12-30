import { Icon } from "@astryxdesign/core/Icon";
import { Link } from "@astryxdesign/core/Link";
import { VisuallyHidden } from "@astryxdesign/core/VisuallyHidden";
import { type Edge, type EdgeProps, Handle, type Node, type NodeProps, Position } from "@xyflow/react";
import type { ReactNode } from "react";
import type { Rail, RouteLayout } from "@/domain/route-map";
import type { RouteView, Station } from "@/domain/views/drawer.view";
import { useCopy } from "@/interface/app/CopyContext";
import type { Copy } from "@/interface/copy/ui-copy";
import { markIcon } from "@/interface/copy/ui-icons";
import { type FlowAriaTexts, FlowStage } from "@/interface/parts/FlowStage";

const BOX = 34;
const HALF = BOX / 2;
const LABEL_ROW = 18;
const LABEL_GAP = 9;

const SILENT: FlowAriaTexts = {
  "node.a11yDescription.default": "",
  "node.a11yDescription.keyboardDisabled": "",
  "node.a11yDescription.ariaLiveMessage": () => "",
  "edge.a11yDescription.default": "",
};

/** 新設: React Flow の箱に渡す値。部品の口が索引つきの型を求める（流用しない） */
type StationData = { readonly station: Station; readonly tall: boolean; readonly why: string | null };
type StationNodeType = Node<StationData, "station">;
/** 新設: React Flow の線に渡す値（流用しない） */
type RailData = { readonly rail: Rail; readonly why: string | null };
type RailEdgeType = Edge<RailData, "rail">;

const CIRCLES = {
  done: { r: 8, fill: "currentColor", strokeWidth: 0 },
  here: { r: 15, fill: "none", strokeWidth: 3 },
  ahead: { r: 6.5, fill: "none", strokeWidth: 3 },
} as const;

const RINGS = { done: 13, here: 18.5, ahead: 13 } as const;

/** 駅の見た目。丸と、今の駅のアイコンと、名前と時間。縦の形だけ、回と戻した理由も添える */
function StationFace({ station, tall, why }: StationData): ReactNode {
  const { lapText, stationNote } = useCopy();
  const circle = CIRCLES[station.state];
  return (
    <span className="lb-stop-face">
      <span className="lb-stop-dot">
        <svg
          viewBox={`${String(-HALF)} ${String(-HALF)} ${String(BOX)} ${String(BOX)}`}
          width={BOX}
          height={BOX}
          aria-hidden="true"
        >
          {station.selected && (
            <circle className="lb-stop-ring" r={RINGS[station.state]} fill="none" stroke="currentColor" />
          )}
          <circle r={circle.r} fill="currentColor" stroke="currentColor" strokeWidth={circle.strokeWidth} />
        </svg>
        {station.mark !== null && (
          <span className="lb-station-icon">
            <Icon icon={markIcon(station.mark.kind)} size="sm" />
          </span>
        )}
      </span>
      <span className="lb-station-text">
        <span className="lb-station-name">
          {station.name}
          {tall && why !== null && <b className="lb-station-lap">{lapText(station.lap)}</b>}
        </span>
        <span className="lb-station-note">{stationNote(station.note)}</span>
        {tall && why !== null && <span className="lb-station-why">{why}</span>}
      </span>
    </span>
  );
}

/** 駅1つ。これから通る駅には行き先が無いので、押せない字のまま置く */
function StationNode({ data }: NodeProps<StationNodeType>): ReactNode {
  const { aheadText, stationSay } = useCopy();
  const { station, why } = data;
  const tone = station.state === "done" ? "done" : station.mark?.tone;
  return (
    <span className="lb-station lb-mark-icon" data-state={station.state} data-tone={tone} data-shown={station.selected}>
      <Handle type="target" position={Position.Left} />
      {station.href === null ? (
        <span className="lb-stop">
          <StationFace {...data} />
          <VisuallyHidden>{aheadText}</VisuallyHidden>
        </span>
      ) : (
        <Link
          className="lb-stop"
          href={station.href}
          label={stationSay(station, why)}
          aria-current={station.selected ? "step" : undefined}
          type="inherit"
          color="inherit"
          display="block"
        >
          <StationFace {...data} />
        </Link>
      )}
      <Handle type="source" position={Position.Right} />
    </span>
  );
}

/** 戻った線の字。広ければ線の右に2行、狭ければ線の下に1行 */
function RailLabel({ label, why }: { readonly label: NonNullable<Rail["label"]>; readonly why: string }): ReactNode {
  const { returnText } = useCopy();
  const { x, y, lap, beside } = label;
  return (
    <g className="lb-rail-label">
      <text x={x} y={y} fill="currentColor">
        {returnText(lap)}
        <tspan className="lb-rail-why" {...(beside ? { x, dy: LABEL_ROW } : { dx: LABEL_GAP })}>
          {why}
        </tspan>
      </text>
    </g>
  );
}

/** 駅を結ぶ線1本と、戻った線に添える字 */
function RailEdge({ data }: EdgeProps<RailEdgeType>): ReactNode {
  if (data === undefined) {
    return null;
  }
  const { rail, why } = data;
  const { path, ahead, label } = rail;
  return (
    <g className="lb-rail" data-ahead={ahead}>
      <path d={path} fill="none" stroke="currentColor" strokeWidth={3} strokeLinecap="round" strokeLinejoin="round" />
      {label !== null && why !== null && <RailLabel label={label} why={why} />}
    </g>
  );
}

const NODE_TYPES = { station: StationNode };
const EDGE_TYPES = { rail: RailEdge };

/** 毎回の描き直しで節を作り直すので、継ぎ目の位置を渡さないと測り直すまで線が消える */
const handlesOf = (): NonNullable<StationNodeType["handles"]> => [
  { type: "target", position: Position.Left, x: 0, y: HALF, width: 1, height: 1 },
  { type: "source", position: Position.Right, x: BOX, y: HALF, width: 1, height: 1 },
];

/** 回が替わった駅にだけ、前の駅がそこへ戻した理由が付く */
const whysOf = (stations: readonly Station[], backText: Copy["backText"]): readonly (string | null)[] =>
  stations.map((station, i) =>
    i > 0 && stations[i - 1]?.lap !== station.lap && station.state !== "ahead" ? backText(station.back) : null,
  );

function nodesOf(
  stations: readonly Station[],
  layout: RouteLayout,
  tall: boolean,
  backText: Copy["backText"],
): StationNodeType[] {
  const whys = whysOf(stations, backText);
  return stations.map((station, i) => {
    const point = layout.points[i] ?? { x: 0, y: 0 };
    return {
      id: station.id,
      type: "station",
      position: { x: point.x - HALF, y: point.y - HALF },
      width: BOX,
      height: BOX,
      measured: { width: BOX, height: BOX },
      handles: handlesOf(),
      data: { station, tall, why: whys[i] ?? null },
      ariaRole: "presentation",
    };
  });
}

/** 線は読み上げから外す。戻した理由は、戻った先の駅の名前が読み上げる */
function edgesOf(stations: readonly Station[], layout: RouteLayout, backText: Copy["backText"]): RailEdgeType[] {
  const whys = whysOf(stations, backText);
  return layout.rails.map((rail, i) => ({
    id: `rail-${String(i)}`,
    type: "rail",
    source: stations[i]?.id ?? "",
    target: stations[i + 1]?.id ?? "",
    data: { rail, why: whys[i + 1] ?? null },
    ariaRole: "presentation",
    domAttributes: { "aria-hidden": true },
  }));
}

/** 路線図。横の形と縦の形の両方を描き、幅に合わない方は CSS が消す */
export function RouteMap({ view }: { readonly view: RouteView }): ReactNode {
  const { UI, backText } = useCopy();
  return (
    <div className="lb-route">
      {[false, true].map((tall) => {
        const layout = tall ? view.tall : view.wide;
        return (
          <div className={tall ? "lb-route-tall" : "lb-route-flat"} key={String(tall)}>
            <FlowStage
              label={UI.route}
              frame={layout.frame}
              nodes={nodesOf(view.stations, layout, tall, backText)}
              edges={edgesOf(view.stations, layout, backText)}
              nodeTypes={NODE_TYPES}
              edgeTypes={EDGE_TYPES}
              ariaTexts={SILENT}
              data={{ "data-shape": tall ? "tall" : "flat" }}
              scroll={tall}
            />
          </div>
        );
      })}
    </div>
  );
}

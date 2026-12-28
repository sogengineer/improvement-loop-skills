import {
  type Edge,
  type EdgeTypes,
  type FitViewOptions,
  type Node,
  type NodeTypes,
  type ProOptions,
  ReactFlow,
  type ReactFlowInstance,
} from "@xyflow/react";
import { type ReactNode, useCallback, useMemo, useRef } from "react";
import type { FlowFrame } from "@/domain/route-map";

const MIN_ZOOM = 0.8;

const MAX_ZOOM = 1;

const FIT: FitViewOptions = { padding: 0, minZoom: MIN_ZOOM, maxZoom: MAX_ZOOM };

const PRO: ProOptions = { hideAttribution: true };

/** 新設: React Flow の読み上げの言葉。図ごとに箱と線の説明を差し替える（流用しない: 部品の既定は英語） */
export type FlowAriaTexts = {
  readonly "node.a11yDescription.default": string;
  readonly "node.a11yDescription.keyboardDisabled": string;
  readonly "node.a11yDescription.ariaLiveMessage": () => string;
  readonly "edge.a11yDescription.default": string;
};

/** 枠の大きさが変わったら図を枠に合わせ直す。狭い幅で隠れたまま開いて広げても、箱と矢印の字が枠からはみ出さない */
function useRefit(): {
  readonly watch: (frame: HTMLElement | null) => (() => void) | undefined;
  readonly ready: (instance: ReactFlowInstance) => void;
} {
  const instance = useRef<ReactFlowInstance | null>(null);
  const watch = useCallback((frame: HTMLElement | null) => {
    if (frame === null) {
      return undefined;
    }
    const observer = new ResizeObserver(() => {
      instance.current?.fitView(FIT).catch(() => false);
    });
    observer.observe(frame);
    return () => {
      observer.disconnect();
    };
  }, []);
  const ready = useCallback((found: ReactFlowInstance) => {
    instance.current = found;
  }, []);
  return { watch, ready };
}

/** 図の枠と同じ縦横の比の見えない SVG。style を書かずに、図の高さを枠の幅から決める */
function FlowRoom({ frame, scroll }: { readonly frame: FlowFrame; readonly scroll: boolean }): ReactNode {
  return (
    <svg
      className="lb-flow-room"
      viewBox={`0 0 ${String(frame.width)} ${String(frame.height)}`}
      {...(scroll ? { width: frame.width } : {})}
      aria-hidden
    />
  );
}

/** 図全体の枠。見せず、fitView が合わせる大きさだけを持つ（弧や小さな箱を含む図の全体に合わせる） */
function FlowFrameBox(): ReactNode {
  return <div className="lb-flow-frame" />;
}

/** 図全体の枠を、見えず読み上げない箱にする。fitView は箱だけに合わせるので、弧や下の余白を含む大きさを箱で持つ */
function frameNode(frame: FlowFrame): Node {
  return {
    id: "frame",
    type: "flowFrame",
    position: { x: 0, y: 0 },
    width: frame.width,
    height: frame.height,
    data: {},
    ariaRole: "presentation",
    domAttributes: { "aria-hidden": true },
    draggable: false,
    selectable: false,
    connectable: false,
    focusable: false,
    zIndex: -1,
  };
}

/** 動かさない図の枠。押せるのは節の中のリンクだけ。scroll（図ごとの選択）は縮めず等倍の幅を持ち（横スクロールの箱は呼び出し側が作る）、既定は枠に合わせる */
export function FlowStage({
  label,
  frame,
  nodes,
  edges,
  nodeTypes,
  edgeTypes,
  ariaTexts,
  data,
  scroll = false,
}: {
  readonly label: string;
  readonly frame: FlowFrame;
  readonly nodes: readonly Node[];
  readonly edges: readonly Edge[];
  readonly nodeTypes: NodeTypes;
  readonly edgeTypes: EdgeTypes;
  readonly ariaTexts: FlowAriaTexts;
  readonly data: Readonly<Record<`data-${string}`, string | number>>;
  readonly scroll?: boolean;
}): ReactNode {
  const { watch, ready } = useRefit();
  const types = useMemo(() => ({ ...nodeTypes, flowFrame: FlowFrameBox }), [nodeTypes]);
  return (
    <figure className="lb-flow" aria-label={label} ref={watch} {...(scroll ? { "data-scroll": "" } : {})} {...data}>
      <FlowRoom frame={frame} scroll={scroll} />
      <div className="lb-flow-stage">
        <ReactFlow
          nodes={[frameNode(frame), ...nodes]}
          edges={[...edges]}
          nodeTypes={types}
          edgeTypes={edgeTypes}
          fitView
          fitViewOptions={FIT}
          onInit={ready}
          ariaLabelConfig={ariaTexts}
          minZoom={MIN_ZOOM}
          maxZoom={MAX_ZOOM}
          nodesDraggable={false}
          nodesConnectable={false}
          nodesFocusable={false}
          edgesFocusable={false}
          elementsSelectable={false}
          panOnDrag={false}
          panOnScroll={false}
          zoomOnScroll={false}
          zoomOnPinch={false}
          zoomOnDoubleClick={false}
          preventScrolling={false}
          panActivationKeyCode={null}
          zoomActivationKeyCode={null}
          disableKeyboardA11y
          proOptions={PRO}
        />
      </div>
    </figure>
  );
}

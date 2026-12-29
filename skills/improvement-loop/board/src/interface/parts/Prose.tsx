import { Heading } from "@astryxdesign/core/Heading";
import { Link } from "@astryxdesign/core/Link";
import { Markdown, type MarkdownComponents } from "@astryxdesign/core/Markdown";
import { Text } from "@astryxdesign/core/Text";
import { Children, isValidElement, type ReactNode } from "react";
import type { FreeText } from "@/contract/free-text";
import { useCopy } from "@/interface/app/CopyContext";

/** 自由文を字にする唯一の部品。行数で切ったときの全文は Text の浮かぶ説明が出す。blank は空の字の代わり */
export function Prose({
  text,
  maxLines = 0,
  type = "inherit",
  display = "block",
  blank = "",
}: {
  readonly text: FreeText | null;
  readonly maxLines?: number;
  readonly type?: "body" | "large" | "supporting" | "inherit";
  readonly display?: "block" | "inline";
  readonly blank?: string;
}): ReactNode {
  if (text === null) {
    return null;
  }
  return (
    <span data-prose="">
      <Text type={type} color="inherit" maxLines={maxLines} display={display}>
        {text.reveal() || blank}
      </Text>
    </span>
  );
}

type ImageProps = { readonly src: string; readonly alt: string };

const imageName = ({ src, alt }: ImageProps): string => (alt === "" ? src : alt);

/** 画像のリンクの中で、画像をまたリンクにすると入れ子になるので、名前だけにする */
const unlinked = (children: ReactNode): ReactNode =>
  Children.map(children, (child) =>
    isValidElement<ImageProps>(child) && child.type === ImageLink ? imageName(child.props) : child,
  );

/** 相対の宛先と # はこの画面の中を指してしまうので、外の URL だけを押せるようにする */
function OutLink({ href, children }: { readonly href: string; readonly children: ReactNode }): ReactNode {
  const { UI } = useCopy();
  return /^https?:\/\//i.test(href) ? (
    <Link href={href} newTabLabel={UI.newTab} isExternalLink type="inherit" color="inherit" hasUnderline>
      {unlinked(children)}
    </Link>
  ) : (
    unlinked(children)
  );
}

function ImageLink(image: ImageProps): ReactNode {
  return <OutLink href={image.src}>{imageName(image)}</OutLink>;
}

type HeadingPart = NonNullable<MarkdownComponents["heading"]>;

const LEVELS = {
  4: { 1: 4, 2: 4, 3: 5, 4: 6, 5: 6, 6: 6 },
  5: { 1: 5, 2: 5, 3: 6, 4: 6, 5: 6, 6: 6 },
} as const;

/** 本文は # からでも ## からでも始まるので、どちらも top の深さにそろえ、見出しの深さを飛ばさない */
function headingFrom(top: 4 | 5): HeadingPart {
  return ({ level, children }) => (
    <Heading className="lb-md-head" level={4} accessibilityLevel={LEVELS[top][level]}>
      {children}
    </Heading>
  );
}

const PARTS: Readonly<Record<4 | 5, Partial<MarkdownComponents>>> = {
  4: { link: OutLink, image: ImageLink, heading: headingFrom(4) },
  5: { link: OutLink, image: ImageLink, heading: headingFrom(5) },
};

/** 自由文を Markdown で出す。差し替えの部品は、描くたびに作ると本文を毎秒組み直すので PARTS に持つ */
export function MarkdownProse({ text, top }: { readonly text: FreeText; readonly top: 4 | 5 }): ReactNode {
  return (
    <div data-prose="">
      <Markdown autolink="gfm" density="compact" components={PARTS[top]}>
        {text.reveal()}
      </Markdown>
    </div>
  );
}

const animate = Element.prototype.animate;

/** happy-dom は取り消した動きの finished を拒否で返し、Astryx はそれを受けないので、取り消しだけを受ける */
function onlyCanceled(error: unknown): void {
  if (!(error instanceof Error && error.name === "AbortError")) {
    throw error;
  }
}

Element.prototype.animate = function quietAnimate(this: Element, ...args: Parameters<Element["animate"]>): Animation {
  const animation = animate.apply(this, args);
  animation.finished.catch(onlyCanceled);
  return animation;
};

// 服務項目拖曳排序的位置計算和自動捲動速度。

// 卡片固定高度，拖曳時才能用位移算出目標位置。
export const cardHeight = 72;
export const cardGap = 12;
export const cardStep = cardHeight + cardGap;

// 手指離可視範圍上緣或下緣多近時開始捲動。
const edgeZone = 80;
export const maxScrollSpeed = 600; // 每秒的點數

// autoScrollSpeed 是清單該捲動的速度：負的往上、正的往下，越靠近邊緣越快。
export function autoScrollSpeed(fingerY: number, viewportTop: number, viewportHeight: number) {
  'worklet';
  const intoTop = viewportTop + edgeZone - fingerY;
  if (intoTop > 0) {
    return -maxScrollSpeed * Math.min(1, intoTop / edgeZone);
  }
  const intoBottom = fingerY - (viewportTop + viewportHeight - edgeZone);
  return intoBottom > 0 ? maxScrollSpeed * Math.min(1, intoBottom / edgeZone) : 0;
}

// targetIndex 是放開時卡片會落在第幾個；scrollDelta 是拖曳開始後清單捲動的量。
export function targetIndex(startIndex: number, translationY: number, scrollDelta: number, count: number) {
  'worklet';
  return Math.min(count - 1, Math.max(0, startIndex + Math.round((translationY + scrollDelta) / cardStep)));
}

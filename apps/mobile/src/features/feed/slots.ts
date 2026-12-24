export const POOL_SIZE = 5;

export const slotOf = (index: number): number => index % POOL_SIZE;

// 每個槽位（0..4）該放第幾支：windowIndex-1 到 windowIndex+3（前一支、畫面上這支、往前三支）中在 [0, count) 範圍內的才放。
// 槽位是 index % 5，所以前後滑動時還在範圍內的影片不會換播放器，一步最多換一個槽位。
export function assignSlots(windowIndex: number, count: number): (number | null)[] {
  const slots: (number | null)[] = Array(POOL_SIZE).fill(null);
  for (let index = windowIndex - 1; index <= windowIndex + 3; index++) {
    if (index >= 0 && index < count) slots[slotOf(index)] = index;
  }
  return slots;
}

// 視窗的中心跟著畫面移動，但在兩支中間來回晃時不動：離目前的視窗超過 0.6 頁才換成最近的那一頁。
// 播放的那支不用這個，照 round 走。
export function windowFor(page: number, previous: number): number {
  if (Math.abs(page - previous) <= 0.6) return previous;
  return Math.max(0, Math.round(page));
}

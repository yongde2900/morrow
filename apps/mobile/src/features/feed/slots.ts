export const POOL_SIZE = 5;

export const slotOf = (index: number): number => index % POOL_SIZE;

// 每個槽位（0..4）該放第幾支：current-1 到 current+3（前一支、目前、往前三支）中在 [0, count) 範圍內的才放。
// 槽位是 index % 5，所以前後滑動時還在範圍內的影片不會換播放器，一步最多換一個槽位。
export function assignSlots(current: number, count: number): (number | null)[] {
  const slots: (number | null)[] = Array(POOL_SIZE).fill(null);
  for (let index = current - 1; index <= current + 3; index++) {
    if (index >= 0 && index < count) slots[slotOf(index)] = index;
  }
  return slots;
}

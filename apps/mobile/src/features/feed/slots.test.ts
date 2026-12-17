import { assignSlots, slotOf } from './slots';

describe('assignSlots', () => {
  it.each([
    [0, 10, [0, 1, null]],
    [1, 10, [0, 1, 2]],
    [4, 10, [3, 4, 5]],
    [9, 10, [9, null, 8]],
    [0, 1, [0, null, null]],
    [0, 0, [null, null, null]],
  ])('assignSlots(%i, %i)', (current, count, expected) => {
    expect(assignSlots(current, count)).toEqual(expected);
  });

  it('keeps two slots in place when moving from 4 to 5', () => {
    const before = assignSlots(4, 10);
    const after = assignSlots(5, 10);
    expect(before).toEqual([3, 4, 5]);
    expect(after).toEqual([6, 4, 5]);
  });

  it('changes at most one slot per step from 0 to 30', () => {
    for (let current = 0; current < 30; current++) {
      const before = assignSlots(current, 40);
      const after = assignSlots(current + 1, 40);
      const changed = before.filter((v, slot) => v !== after[slot]).length;
      expect(changed).toBeLessThanOrEqual(1);
    }
  });

  it('slotOf is index % 3', () => {
    expect([0, 1, 2, 3, 7].map(slotOf)).toEqual([0, 1, 2, 0, 1]);
  });
});

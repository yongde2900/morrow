import { assignSlots, POOL_SIZE, slotOf, windowFor } from './slots';

describe('assignSlots', () => {
  it.each([
    [0, 10, [0, 1, 2, 3, null]],
    [1, 10, [0, 1, 2, 3, 4]],
    [4, 10, [5, 6, 7, 3, 4]],
    [7, 10, [null, 6, 7, 8, 9]],
    [9, 10, [null, null, null, 8, 9]],
    [0, 1, [0, null, null, null, null]],
    [0, 0, [null, null, null, null, null]],
  ])('assignSlots(%i, %i)', (current, count, expected) => {
    expect(assignSlots(current, count)).toEqual(expected);
  });

  it('keeps four slots in place when moving from 4 to 5', () => {
    const before = assignSlots(4, 12);
    const after = assignSlots(5, 12);
    expect(before).toEqual([5, 6, 7, 3, 4]);
    expect(after).toEqual([5, 6, 7, 8, 4]);
  });

  it('changes at most one slot per step from 0 to 30', () => {
    for (let current = 0; current < 30; current++) {
      const before = assignSlots(current, 40);
      const after = assignSlots(current + 1, 40);
      const changed = before.filter((v, slot) => v !== after[slot]).length;
      expect(changed).toBeLessThanOrEqual(1);
    }
  });

  it('leaves out-of-range indices null, one behind and three ahead', () => {
    const slots = assignSlots(5, 7);
    expect(slots.filter((v) => v !== null).sort()).toEqual([4, 5, 6]);
    expect(assignSlots(5, 100).filter((v) => v !== null).sort()).toEqual([4, 5, 6, 7, 8]);
    expect(assignSlots(0, 100).filter((v) => v !== null).sort()).toEqual([0, 1, 2, 3]);
  });

  it('pool has five slots and slotOf is index % 5', () => {
    expect(POOL_SIZE).toBe(5);
    expect([0, 1, 2, 3, 4, 5, 7].map(slotOf)).toEqual([0, 1, 2, 3, 4, 0, 2]);
  });
});

describe('windowFor', () => {
  it.each([
    [0.5, 0, 0],
    [0.6, 0, 0],
    [0.61, 0, 1],
    [0.5, 1, 1],
    [0.4, 1, 1],
    [0.39, 1, 0],
    [2.7, 0, 3],
    [-0.5, 0, 0],
    [3.0, 3, 3],
  ])('page %f from window %i -> %i', (page, previous, expected) => {
    expect(windowFor(page, previous)).toBe(expected);
  });
});

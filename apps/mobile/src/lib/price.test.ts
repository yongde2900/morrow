import { formatPrice } from './price';

describe('formatPrice', () => {
  it.each([
    [3200, true, 'NT$ 3,200 起'],
    [800, false, 'NT$ 800'],
    [0, false, 'NT$ 0'],
    [1000000, false, 'NT$ 1,000,000'],
  ])('formats %d (starting: %s)', (price, isStarting, expected) => {
    expect(formatPrice(price, isStarting)).toBe(expected);
  });
});

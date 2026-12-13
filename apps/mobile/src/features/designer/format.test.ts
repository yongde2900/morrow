import { formatPrice, formatServiceMeta, lineUrl } from './format';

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

describe('formatServiceMeta', () => {
  const service = { id: 's1', name: '染髮', price: 3200, priceIsStarting: true };

  it('shows the duration before the price', () => {
    expect(formatServiceMeta({ ...service, durationMinutes: 150 })).toBe('約 150 分鐘 · NT$ 3,200 起');
  });

  it('shows only the price without a duration', () => {
    expect(formatServiceMeta({ ...service, price: 1500 })).toBe('NT$ 1,500 起');
  });
});

describe('lineUrl', () => {
  it('opens an official account', () => {
    expect(lineUrl('@abc1234')).toBe('https://line.me/R/ti/p/@abc1234');
  });

  it('opens a personal id', () => {
    expect(lineUrl('amber.mori')).toBe('https://line.me/ti/p/~amber.mori');
  });
});

import { formatDate } from './date';

// 時區由 jest.globalSetup.js 固定在台北。
describe('date', () => {
  it('formats as year, month and day', () => {
    expect(formatDate('2026-12-25T03:00:00Z')).toBe('2026 年 12 月 25 日');
  });

  it('uses the device time zone, not UTC', () => {
    expect(formatDate('2026-12-31T20:00:00Z')).toBe('2027 年 1 月 1 日');
  });
});

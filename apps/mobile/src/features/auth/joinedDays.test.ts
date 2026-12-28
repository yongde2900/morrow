import { joinedDays } from './joinedDays';

const local = (y: number, m: number, d: number, h = 0, min = 0) => new Date(y, m - 1, d, h, min);

describe('joinedDays', () => {
  it('counts the signup day as day 1', () => {
    expect(joinedDays(local(2026, 12, 24, 9).toISOString(), local(2026, 12, 24, 23, 59))).toBe(1);
  });

  it('changes at local midnight, not after 24 hours', () => {
    expect(joinedDays(local(2026, 12, 24, 23, 50).toISOString(), local(2026, 12, 25, 0, 10))).toBe(2);
  });

  it('never goes below day 1 when the phone clock is behind the server', () => {
    expect(joinedDays(local(2026, 12, 25, 0, 5).toISOString(), local(2026, 12, 24, 23, 55))).toBe(1);
  });

  it('counts across months and years', () => {
    expect(joinedDays(local(2026, 11, 30).toISOString(), local(2027, 1, 1))).toBe(33);
  });
});

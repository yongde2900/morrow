import { requestDateOf } from './deletionDates';

// 時區由 jest.globalSetup.js 固定在台北。
describe('deletionDates', () => {
  it('derives the request date as 14 days before the deletion time', () => {
    expect(requestDateOf('2026-12-25T03:00:00Z')).toBe('2026 年 12 月 11 日');
  });
});

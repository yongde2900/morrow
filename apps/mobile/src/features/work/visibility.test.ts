import { visibility, visibilityLabel, workName } from './visibility';

describe('visibility', () => {
  it('tells the states apart', () => {
    expect(visibility({ status: 'published', unlisted: false })).toBe('public');
    expect(visibility({ status: 'published' })).toBe('public');
    expect(visibility({ status: 'published', unlisted: true })).toBe('unlisted');
    expect(visibility({ status: 'hidden', unlisted: true })).toBe('hidden');
    expect(visibility({ status: 'processing' })).toBe('processing');
    expect(visibility({ status: 'draft' })).toBe('draft');
  });

  it('has a label for each state', () => {
    expect(visibilityLabel).toEqual({
      public: '已發布',
      unlisted: '已下架',
      hidden: '被管理員下架',
      processing: '處理中',
      failed: '處理失敗',
      draft: '草稿',
    });
  });

  it('falls back to a default work name', () => {
    expect(workName({ description: '' })).toBe('作品');
    expect(workName({ description: '染髮' })).toBe('染髮');
  });
});

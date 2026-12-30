import type { Work } from '@/api/gen/models';

export type Visibility = 'public' | 'unlisted' | 'hidden' | 'processing' | 'failed' | 'draft';

// visibility 是作品對顧客的狀態：public 是顧客看得到；unlisted 是自己下架；hidden 是被管理員下架；draft 是草稿。
export const visibility = (work: Pick<Work, 'status' | 'unlisted'>): Visibility =>
  work.status === 'published' ? (work.unlisted === true ? 'unlisted' : 'public') : work.status;

export const visibilityLabel: Record<Visibility, string> = {
  public: '已發布',
  unlisted: '已下架',
  hidden: '被管理員下架',
  processing: '處理中',
  failed: '處理失敗',
  draft: '草稿',
};

export const workName = (work: Pick<Work, 'description'>) => work.description || '作品';

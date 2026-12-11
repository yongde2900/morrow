import type { DesignerSkill } from '@/api/gen/models';

// 順序和 API 的 DesignerSkill enum 相同。
export const skillOptions: { value: DesignerSkill; label: string }[] = [
  { value: 'hair', label: '美髮' },
  { value: 'nail', label: '美甲' },
  { value: 'lash', label: '美睫' },
  { value: 'brow', label: '霧眉' },
  { value: 'makeup', label: '彩妝' },
];

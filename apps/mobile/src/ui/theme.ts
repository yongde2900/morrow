// 設計 token：和 docs/tech-stack.md「設計色票」一致。畫面和元件一律從這裡取顏色，不寫死色碼（ui/theme.test.ts 會檢查）。
export const colors = {
  accent: '#D6336C',
  ink: '#2B1B24',
  muted: '#6E5763',
  ground: '#FFF7F8',
  surface: '#FFFFFF',
  onAccent: '#FFFFFF',
  border: '#EBD5DD',
  divider: '#F0E1E6',
  chip: '#FFF0F4',
  // 錯誤文字：比 accent 深，在 ground 上的對比才達到 4.5:1。
  error: '#B4234F',
} as const;

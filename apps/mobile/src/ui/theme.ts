import { Platform } from 'react-native';

// 設計 token：和 docs/tech-stack.md「設計色票」一致。畫面和元件一律從這裡取顏色，不寫死色碼（ui/theme.test.ts 會檢查）。
export const colors = {
  accent: '#D6336C',
  ink: '#2B1B24',
  muted: '#6E5763',
  ground: '#FFF7F8',
  surface: '#FFFFFF',
  onAccent: '#FFFFFF',
  // 深色影片底上的次要文字。
  onDarkMuted: '#F3E6EC',
  // 首頁分頁列未選取的圖示和文字色。
  onDarkInactive: '#C9B6BF',
  border: '#EBD5DD',
  divider: '#F0E1E6',
  chip: '#FFF0F4',
  // 沒有頭像照片時的圓形底色。
  avatar: '#F6D6DF',
  // 草稿標籤的底色（畫布 ProWorks）。
  draftChip: '#F2ECEF',
  // 錯誤文字：比 accent 深，在 ground 上的對比才達到 4.5:1。
  error: '#B4234F',
} as const;

// 字型 token：字型檔由 app.json 的 expo-font plugin 打包。
// iOS 用字型檔內的 PostScript 名稱，Android 用檔名；名稱錯了不會報錯，只會變回系統字型。
export const fonts = Platform.select({
  ios: {
    regular: 'NotoSansTC-Regular',
    medium: 'NotoSansTC-Medium',
    bold: 'NotoSansTC-Bold',
    brand: 'DMSerifDisplay-Regular',
  },
  default: {
    regular: 'NotoSansTC_400Regular',
    medium: 'NotoSansTC_500Medium',
    bold: 'NotoSansTC_700Bold',
    brand: 'DMSerifDisplay_400Regular',
  },
});

import fs from 'fs';
import path from 'path';

import { colors, fonts } from './theme';

const srcRoot = path.join(__dirname, '..');
const appRoot = path.join(srcRoot, '..');

const tokenFiles = [path.join('ui', 'theme.ts'), path.join('ui', 'theme.test.ts')];

// 走訪 src 底下的 .ts/.tsx，略過 token 本身（ui/theme.ts 和這個測試）和 api/gen/（產生的程式碼）；ui/ 的其他檔案一樣要檢查。
const sourceFiles = (dir: string): string[] =>
  fs.readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      return path.relative(srcRoot, full) === path.join('api', 'gen') ? [] : sourceFiles(full);
    }
    return /\.(ts|tsx)$/.test(entry.name) && !tokenFiles.includes(path.relative(srcRoot, full)) ? [full] : [];
  });

const hexLiteral = /['"`]#(?:[0-9a-fA-F]{3,4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})['"`]/;
const fontFamilyLiteral = /fontFamily:\s*['"`]/;

const fontFiles = [
  '../../node_modules/@expo-google-fonts/noto-sans-tc/400Regular/NotoSansTC_400Regular.ttf',
  '../../node_modules/@expo-google-fonts/noto-sans-tc/500Medium/NotoSansTC_500Medium.ttf',
  '../../node_modules/@expo-google-fonts/noto-sans-tc/700Bold/NotoSansTC_700Bold.ttf',
  '../../node_modules/@expo-google-fonts/dm-serif-display/400Regular/DMSerifDisplay_400Regular.ttf',
];

describe('design tokens', () => {
  it('screens and components take colors from ui/theme instead of hard-coding them', () => {
    const offenders = sourceFiles(srcRoot)
      .filter((file) => hexLiteral.test(fs.readFileSync(file, 'utf8')))
      .map((file) => path.relative(srcRoot, file));
    expect(offenders).toEqual([]);
  });

  it('pins the palette values (keep in sync with docs/tech-stack.md)', () => {
    expect(colors).toEqual({
      accent: '#D6336C',
      ink: '#2B1B24',
      muted: '#6E5763',
      ground: '#FFF7F8',
      surface: '#FFFFFF',
      onAccent: '#FFFFFF',
      onDarkMuted: '#F3E6EC',
      tabBarDark: '#140D11',
      onDarkInactive: '#C9B6BF',
      border: '#EBD5DD',
      divider: '#F0E1E6',
      chip: '#FFF0F4',
      avatar: '#F6D6DF',
      error: '#B4234F',
    });
  });

  it('screens and components take fonts from ui/theme instead of hard-coding them', () => {
    const offenders = sourceFiles(srcRoot)
      .filter((file) => fontFamilyLiteral.test(fs.readFileSync(file, 'utf8')))
      .map((file) => path.relative(srcRoot, file));
    expect(offenders).toEqual([]);
  });

  it('embeds the four font files through the expo-font config plugin', () => {
    const { expo } = JSON.parse(fs.readFileSync(path.join(appRoot, 'app.json'), 'utf8'));
    const plugin = expo.plugins.find((entry: unknown) => Array.isArray(entry) && entry[0] === 'expo-font');
    expect(plugin?.[1].fonts).toEqual(fontFiles);
    expect(fontFiles.filter((file) => !fs.existsSync(path.join(appRoot, file)))).toEqual([]);
  });

  it('pins the font family names per platform', () => {
    // Jest（jest-expo）預設 Platform.OS 是 ios
    expect(fonts).toEqual({
      regular: 'NotoSansTC-Regular',
      medium: 'NotoSansTC-Medium',
      bold: 'NotoSansTC-Bold',
      brand: 'DMSerifDisplay-Regular',
    });
  });
});

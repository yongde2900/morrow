import fs from 'fs';
import path from 'path';

import { colors } from './theme';

const srcRoot = path.join(__dirname, '..');

const tokenFiles = [path.join('ui', 'theme.ts'), path.join('ui', 'theme.test.ts')];

// 走訪 src 底下的 .ts/.tsx，略過色票本身（ui/theme.ts 和這個測試）和 api/gen/（產生的程式碼）；ui/ 的其他檔案一樣要檢查。
const sourceFiles = (dir: string): string[] =>
  fs.readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      return path.relative(srcRoot, full) === path.join('api', 'gen') ? [] : sourceFiles(full);
    }
    return /\.(ts|tsx)$/.test(entry.name) && !tokenFiles.includes(path.relative(srcRoot, full)) ? [full] : [];
  });

const hexLiteral = /['"`]#(?:[0-9a-fA-F]{3,4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})['"`]/;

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
      border: '#EBD5DD',
      divider: '#F0E1E6',
      chip: '#FFF0F4',
      error: '#B4234F',
    });
  });
});

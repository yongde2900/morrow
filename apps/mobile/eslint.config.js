// https://docs.expo.dev/guides/using-eslint/
const fs = require('node:fs');
const { defineConfig } = require('eslint/config');
const expoConfig = require('eslint-config-expo/flat');

// App 的依賴方向（根目錄 CLAUDE.md「App 分層」）：app/ → features/ → ui/、api/、lib/。
// shortcut: 只檢查 @/ 開頭的 import；跨資料夾的相對路徑（../../）不會被擋，出現時再補規則。
const noApp = { regex: '^@/app(/|$)', message: 'app/ 是頁面，其他資料夾不 import 它。' };
const noFeatures = { regex: '^@/features(/|$)', message: 'ui/、api/、lib/ 不 import feature。' };
const noApi = { regex: '^@/api(/|$)', message: 'ui/ 不呼叫 API。' };
const noApiGen = { regex: '^@/api/gen(/|$)', message: '只有 features/ 使用 api/gen/。' };
const restrict = (files, patterns) => ({
  files,
  rules: { 'no-restricted-imports': ['error', { patterns }] },
});
const features = fs.readdirSync(`${__dirname}/src/features`);

module.exports = defineConfig([
  expoConfig,
  {
    // src/api/gen 由 orval 產生，不手動修改。
    ignores: ['dist/*', 'src/api/gen/**'],
  },
  {
    // jest.mock 的 factory 不能參考外面的 import，只能在裡面用 require。
    files: ['**/*.test.ts', '**/*.test.tsx', 'jest.setup.js'],
    rules: { '@typescript-eslint/no-require-imports': 'off' },
  },
  {
    files: ['jest.setup.js'],
    languageOptions: { globals: { jest: 'readonly' } },
  },
  restrict(['src/app/**'], [noApiGen]),
  restrict(['src/ui/**'], [noApp, noFeatures, noApi]),
  restrict(['src/lib/**'], [noApp, noFeatures, noApiGen]),
  restrict(['src/api/**'], [noApp, noFeatures]),
  ...features.map((f) =>
    restrict(
      [`src/features/${f}/**`],
      [
        noApp,
        {
          regex: `^@/features/(?!${f}(/|$))`,
          message: 'feature 之間不互相 import；需要組合時在 app/ 的頁面組合，或由頁面傳入元件。',
        },
      ],
    ),
  ),
]);

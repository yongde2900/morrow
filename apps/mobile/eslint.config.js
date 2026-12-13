// https://docs.expo.dev/guides/using-eslint/
const { defineConfig } = require('eslint/config');
const expoConfig = require('eslint-config-expo/flat');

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
]);

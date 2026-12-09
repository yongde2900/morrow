import { defineConfig } from 'orval';

// 從 api/openapi.yaml 產生程式碼到 src/api/gen/，不要手改；改規格後執行 `make gen`。
export default defineConfig({
  morrow: {
    input: { target: '../../api/openapi.yaml' },
    output: {
      mode: 'tags-split',
      client: 'react-query',
      target: 'src/api/gen/endpoints',
      schemas: 'src/api/gen/models',
      clean: true,
      override: {
        mutator: { path: 'src/api/fetcher.ts', name: 'fetcher' },
      },
    },
  },
  morrowZod: {
    input: { target: '../../api/openapi.yaml' },
    output: {
      mode: 'tags-split',
      client: 'zod',
      target: 'src/api/gen/endpoints',
      fileExtension: '.zod.ts',
    },
  },
});

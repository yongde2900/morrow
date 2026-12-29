import { readdirSync } from 'node:fs';
import { join, relative, sep } from 'node:path';

import { renderRouter, screen } from 'expo-router/testing-library';

import { useAuthStore } from '@/features/auth/store';

jest.mock('expo-secure-store', () => ({
  getItemAsync: jest.fn(async () => null),
  setItemAsync: jest.fn(async () => undefined),
  deleteItemAsync: jest.fn(async () => undefined),
}));
jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const appDir = join(__dirname, '..', 'app');

// routeFiles 回傳 src/app 底下所有路由檔（Expo Router 把 .tsx、.ts、.jsx、.js 都當路由）的相對路徑，分隔符一律用 /。
function routeFiles(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) {
      return routeFiles(path);
    }
    return /\.[jt]sx?$/.test(entry.name) ? [relative(appDir, path).split(sep).join('/')] : [];
  });
}

describe('route groups', () => {
  it('puts every route under (app) or (auth) so the root layout protects it', () => {
    const outside = routeFiles(appDir).filter(
      (file) => file !== '_layout.tsx' && !file.startsWith('(app)/') && !file.startsWith('(auth)/'),
    );
    expect(outside).toEqual([]);
  });

  it('shows the login screen instead of a signed-in page when signed out', async () => {
    global.fetch = jest.fn(async () => new Response('{}', { status: 200 })) as unknown as typeof fetch;
    useAuthStore.setState({ status: 'loading', token: null });

    await renderRouter('./src/app', { initialUrl: '/settings' });

    expect(await screen.findByText('歡迎回來')).toBeTruthy();
    expect(screen.queryByText('帳號')).toBeNull();
    await screen.unmount();
  });
});

import { fireEvent, renderRouter, screen } from 'expo-router/testing-library';

import { useAuthStore } from '@/features/auth/store';

const mockStorage = new Map<string, string>();

jest.mock('expo-secure-store', () => ({
  getItemAsync: jest.fn(async (key: string) => mockStorage.get(key) ?? null),
  setItemAsync: jest.fn(async (key: string, value: string) => void mockStorage.set(key, value)),
  deleteItemAsync: jest.fn(async (key: string) => void mockStorage.delete(key)),
}));
jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

let user = { id: '1', email: 'amy@example.com', nickname: 'Amy', createdAt: '2026-12-09T00:00:00Z', isDesigner: false };
const patchBodies: unknown[] = [];

const fetchMock = jest.fn(async (url: string, init?: RequestInit) => {
  const route = `${init?.method ?? 'GET'} ${new URL(url).pathname}`;
  switch (route) {
    case 'GET /v1/me':
      return json(200, user);
    case 'PATCH /v1/me':
      patchBodies.push(JSON.parse(init!.body as string));
      user = { ...user, ...JSON.parse(init!.body as string) };
      return json(200, user);
    case 'GET /v1/me/designer-application':
      return json(200, { application: null });
    default:
      return json(404, { code: 'NOT_FOUND', title: route, status: 404 });
  }
});

const originalFetch = global.fetch;
afterAll(() => {
  global.fetch = originalFetch;
});
beforeEach(() => {
  mockStorage.clear();
  mockStorage.set('morrow.session-token', 'tok-1');
  user = { id: '1', email: 'amy@example.com', nickname: 'Amy', createdAt: '2026-12-09T00:00:00Z', isDesigner: false };
  patchBodies.length = 0;
  global.fetch = fetchMock as unknown as typeof fetch;
  useAuthStore.setState({ status: 'loading', token: null });
});

it('shows the nickname on the Me tab, edits it from settings and shows the new one', async () => {
  await renderRouter('./src/app', { initialUrl: '/me' });

  expect(await screen.findByText('Amy')).toBeTruthy();
  await fireEvent.press(screen.getByRole('button', { name: '設定' }));

  expect(await screen.findByText('amy@example.com')).toBeTruthy();
  expect(screen).toHavePathname('/settings');
  expect(screen.getByText('Amy')).toBeTruthy();

  await fireEvent.press(screen.getByRole('button', { name: /暱稱/ }));
  expect(screen).toHavePathname('/settings/nickname');
  await fireEvent.changeText(await screen.findByLabelText('暱稱'), 'Amy Lin');
  await fireEvent.press(screen.getByRole('button', { name: '儲存' }));

  expect(await screen.findByText('Amy Lin')).toBeTruthy();
  expect(screen).toHavePathname('/settings');
  expect(patchBodies).toEqual([{ nickname: 'Amy Lin' }]);
});

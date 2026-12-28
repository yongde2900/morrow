import { fireEvent, renderRouter, screen } from 'expo-router/testing-library';

import { useAuthStore } from '@/features/auth/store';

const mockStorage = new Map<string, string>();

jest.mock('expo-secure-store', () => ({
  getItemAsync: jest.fn(async (key: string) => mockStorage.get(key) ?? null),
  setItemAsync: jest.fn(async (key: string, value: string) => void mockStorage.set(key, value)),
  deleteItemAsync: jest.fn(async (key: string) => void mockStorage.delete(key)),
}));
jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);
jest.mock('expo-video', () => ({
  useVideoPlayer: () => ({ loop: false, play: jest.fn(), pause: jest.fn() }),
  VideoView: () => null,
}));

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const user = { id: 'u1', email: 'amber@example.com', nickname: 'Amber', createdAt: '2026-12-09T00:00:00Z', isDesigner: true };
const hiddenWork = {
  id: 'w1',
  status: 'hidden',
  hiddenReason: '違反社群規範',
  description: '韓系染髮',
  tags: [],
  coverUrl: 'https://video.example/cover.jpg',
  playbackUrl: 'https://video.example/w1.m3u8',
  createdAt: '2026-12-01T00:00:00Z',
  designer: { userId: 'u1', displayName: 'Amber' },
};

const fetchMock = jest.fn(async (url: string, init?: RequestInit) => {
  const route = `${init?.method ?? 'GET'} ${new URL(url).pathname}`;
  switch (route) {
    case 'GET /v1/me':
      return json(200, user);
    case 'GET /v1/me/designer-application':
      return json(200, { application: null });
    case 'GET /v1/designers/u1':
      return json(200, { userId: 'u1', displayName: 'Amber', skills: ['hair'], services: [] });
    case 'GET /v1/me/works':
      return json(200, { items: [hiddenWork] });
    case 'GET /v1/works/w1':
      return json(200, hiddenWork);
    default:
      return json(404, { code: 'NOT_FOUND', title: route });
  }
});

const originalFetch = global.fetch;
afterAll(() => {
  global.fetch = originalFetch;
});
beforeEach(() => {
  mockStorage.clear();
  mockStorage.set('morrow.session-token', 'tok-1');
  global.fetch = fetchMock as unknown as typeof fetch;
  useAuthStore.setState({ status: 'loading', token: null });
});

it('opens a hidden work from the designer page and tells the designer customers cannot see it', async () => {
  await renderRouter('./src/app', { initialUrl: '/me' });

  await screen.findByText('Amber');
  await fireEvent.press(screen.getByRole('button', { name: /我的設計師頁/ }));
  await fireEvent.press(await screen.findByRole('button', { name: '被管理員下架：韓系染髮' }));

  expect(await screen.findByText('被管理員下架，顧客看不到這支作品')).toBeTruthy();
  expect(screen.getByText('違反社群規範')).toBeTruthy();
});

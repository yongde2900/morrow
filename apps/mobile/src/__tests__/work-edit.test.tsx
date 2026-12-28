import { fireEvent, renderRouter, screen, waitFor } from 'expo-router/testing-library';

import { useAuthStore } from '@/features/auth/store';

const mockStorage = new Map<string, string>();

jest.mock('expo-secure-store', () => ({
  getItemAsync: jest.fn(async (key: string) => mockStorage.get(key) ?? null),
  setItemAsync: jest.fn(async (key: string, value: string) => void mockStorage.set(key, value)),
  deleteItemAsync: jest.fn(async (key: string) => void mockStorage.delete(key)),
}));
jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);
// player 只需要能掛事件；封面的互動在 CoverPicker.test.tsx 測。
jest.mock('expo-video', () => ({
  useVideoPlayer: () => ({ playing: false, addListener: () => ({ remove: () => {} }), pause: () => {} }),
  VideoView: () => null,
}));

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const user = { id: 'u1', email: 'amber@example.com', createdAt: '2026-12-09T00:00:00Z', isDesigner: true };
const initialWork = {
  id: 'w1',
  status: 'published',
  description: '韓系染髮',
  tags: [{ id: 't1', name: '層次剪' }],
  coverUrl: 'https://video.example/w1.jpg',
  playbackUrl: 'https://video.example/w1.m3u8',
  durationMs: 20_000,
  coverTimeMs: 1_000,
  unlisted: false,
  pinned: false,
  createdAt: '2026-12-01T00:00:00Z',
  designer: { userId: 'u1', displayName: 'Amber' },
};
let work = initialWork;
let puts: unknown[] = [];

const fetchMock = jest.fn(async (url: string, init?: RequestInit) => {
  const { pathname } = new URL(url);
  const route = `${init?.method ?? 'GET'} ${pathname}`;
  if (route === 'PUT /v1/me/works/w1/content') {
    const body = JSON.parse(init!.body as string);
    puts.push(body);
    work = { ...work, description: body.description, coverTimeMs: body.coverTimeMs, tags: body.tags.map((name: string) => ({ id: name, name })) };
    return json(200, work);
  }
  switch (route) {
    case 'GET /v1/me':
      return json(200, user);
    case 'GET /v1/me/designer-application':
      return json(200, { application: null });
    case 'GET /v1/designers/u1':
      return json(200, { userId: 'u1', displayName: 'Amber', skills: ['hair'], services: [] });
    case 'GET /v1/me/works':
    case 'GET /v1/designers/u1/works':
      return json(200, { items: [work] });
    case 'GET /v1/works/w1':
      return json(200, work);
    case 'GET /v1/style-tags':
      return json(200, { items: [] });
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
  work = initialWork;
  puts = [];
  global.fetch = fetchMock as unknown as typeof fetch;
  useAuthStore.setState({ status: 'loading', token: null });
});

it('edits a work from the manage screen', async () => {
  await renderRouter('./src/app', { initialUrl: '/designer/works' });
  await fireEvent.press(await screen.findByRole('button', { name: '更多操作：韓系染髮' }));
  await fireEvent.press(screen.getByRole('button', { name: '編輯作品' }));

  const description = await screen.findByLabelText('作品描述');
  expect(description).toHaveDisplayValue('韓系染髮');
  await fireEvent.changeText(description, '霧感短髮');
  await fireEvent.press(screen.getByRole('button', { name: '儲存變更' }));

  await waitFor(() => expect(puts).toEqual([{ description: '霧感短髮', tags: ['層次剪'], coverTimeMs: 1_000 }]));
  expect(await screen.findByTestId('manage-screen')).toBeOnTheScreen();
  expect(await screen.findByText('霧感短髮')).toBeOnTheScreen();
});

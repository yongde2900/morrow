import * as SecureStore from 'expo-secure-store';
import { act, fireEvent, renderRouter, screen } from 'expo-router/testing-library';

import { useAuthStore } from '@/features/auth/store';
import { useServiceStatus } from '@/features/service/store';

const mockStorage = new Map<string, string>();

jest.mock('expo-secure-store', () => ({
  getItemAsync: jest.fn(async (key: string) => mockStorage.get(key) ?? null),
  setItemAsync: jest.fn(async (key: string, value: string) => void mockStorage.set(key, value)),
  deleteItemAsync: jest.fn(async (key: string) => void mockStorage.delete(key)),
}));
jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const user = { id: '1', email: 'amy@example.com', nickname: 'Amy', createdAt: '2026-12-09T00:00:00Z', isDesigner: false };
// 假後端的狀態：unreachable 是連不上，gateway 是 proxy 回 503，broken 是 /v1/me 回 500。
let backend: 'up' | 'unreachable' | 'gateway' | 'broken' = 'up';

const fetchMock = jest.fn(async (url: string) => {
  if (backend === 'unreachable') {
    throw new TypeError('Network request failed');
  }
  if (backend === 'gateway') {
    return new Response('Service Unavailable', { status: 503 });
  }
  const path = new URL(url).pathname;
  switch (path) {
    case '/v1/app/config':
      return json(200, {});
    case '/v1/me':
      return backend === 'broken' ? json(500, { code: 'INTERNAL', title: 'x', status: 500 }) : json(200, user);
    case '/v1/me/designer-application':
      return json(200, { application: null });
    default:
      return json(404, { code: 'NOT_FOUND', title: path, status: 404 });
  }
});

const renderApp = (initialUrl = '/') => renderRouter('./src/app', { initialUrl });
const advance = (ms: number) => act(() => jest.advanceTimersByTimeAsync(ms));

const title = '暫時無法連線到 Morrow';

describe('service unavailable screen', () => {
  beforeEach(() => {
    jest.useFakeTimers();
    mockStorage.clear();
    backend = 'up';
    global.fetch = fetchMock as unknown as typeof fetch;
    fetchMock.mockClear();
    useAuthStore.setState({ status: 'loading', token: null });
    useServiceStatus.setState({ status: 'available' });
  });

  afterEach(async () => {
    // 趁還是 fake timers 時卸載：停止重新連線，卸載時排的計時器（query 的 gc）也能一起清掉。
    await screen.unmount();
    useServiceStatus.setState({ status: 'available' });
    jest.clearAllTimers();
    jest.useRealTimers();
  });

  it('covers the home page while the API is unreachable and loads it after recovery', async () => {
    mockStorage.set('morrow.session-token', 'tok-1');
    backend = 'unreachable';
    await renderApp('/me');

    expect(await screen.findByText(title)).toBeTruthy();

    backend = 'up';
    await advance(1_000);

    expect(screen.queryByText(title)).toBeNull();
    expect(await screen.findByText('Amy')).toBeTruthy();
  });

  it('keeps the login form input across the outage', async () => {
    await renderApp('/login');
    await screen.findByText('歡迎回來');
    await fireEvent.changeText(screen.getByLabelText('Email'), 'amy@example.com');
    await fireEvent.changeText(screen.getByLabelText('密碼'), 'correct-horse');

    backend = 'gateway';
    await fireEvent.press(screen.getByRole('button', { name: '登入' }));
    expect(await screen.findByText(title)).toBeTruthy();

    backend = 'up';
    await advance(1_000);

    expect(screen.queryByText(title)).toBeNull();
    expect(screen.getByLabelText('Email').props.value).toBe('amy@example.com');
    expect(screen.getByLabelText('密碼').props.value).toBe('correct-horse');
    expect(screen.getByText('連線中斷，請再試一次')).toBeTruthy();
  });

  it('also covers the app while the session token is still loading', async () => {
    jest.mocked(SecureStore.getItemAsync).mockImplementationOnce(() => new Promise(() => {}));
    backend = 'unreachable';
    await renderApp();
    expect(screen.queryByText(title)).toBeNull();

    await act(() => useServiceStatus.getState().markUnavailable());

    expect(useAuthStore.getState().status).toBe('loading');
    expect(screen.getByText(title)).toBeTruthy();
  });

  it('does not cover the app on a 500 response', async () => {
    mockStorage.set('morrow.session-token', 'tok-1');
    backend = 'broken';
    await renderApp('/me');
    await advance(1_000);

    expect(fetchMock.mock.calls.some(([url]) => new URL(url).pathname === '/v1/me')).toBe(true);
    expect(useServiceStatus.getState().status).toBe('available');
    expect(screen.queryByText(title)).toBeNull();
  });
});

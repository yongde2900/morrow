import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook } from '@testing-library/react-native';
import type { PropsWithChildren } from 'react';
import { AppState, type AppStateStatus } from 'react-native';

import { initServiceStatus, useServiceStatus } from '../store';
import { useReconnect } from './useReconnect';

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const fetchMock = jest.fn();
let inFlight = 0;
let maxInFlight = 0;
let appStateListeners: ((state: AppStateStatus) => void)[] = [];

// 假後端卡住不回應，直到請求被取消。
const hang = (_url: string, init: RequestInit) =>
  new Promise<Response>((_resolve, reject) => {
    inFlight += 1;
    maxInFlight = Math.max(maxInFlight, inFlight);
    init.signal?.addEventListener('abort', () => {
      inFlight -= 1;
      reject(Object.assign(new Error('Aborted'), { name: 'AbortError' }));
    });
  });

const advance = (ms: number) => act(() => jest.advanceTimersByTimeAsync(ms));
const changeAppState = (state: AppStateStatus) =>
  act(async () => {
    appStateListeners.forEach((listener) => listener(state));
    await jest.advanceTimersByTimeAsync(0);
  });

describe('useReconnect', () => {
  let queryClient: QueryClient;
  let invalidate: jest.SpyInstance;

  const renderReconnect = async () => {
    const wrapper = ({ children }: PropsWithChildren) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );
    const result = await renderHook(() => useReconnect(), { wrapper });
    await advance(0);
    return result;
  };

  beforeEach(() => {
    jest.useFakeTimers();
    fetchMock.mockReset();
    global.fetch = fetchMock;
    inFlight = 0;
    maxInFlight = 0;
    appStateListeners = [];
    jest.spyOn(AppState, 'addEventListener').mockImplementation((_type, listener) => {
      const added = listener as (state: AppStateStatus) => void;
      appStateListeners.push(added);
      return {
        remove: () => {
          appStateListeners = appStateListeners.filter((item) => item !== added);
        },
      };
    });
    queryClient = new QueryClient();
    invalidate = jest.spyOn(queryClient, 'invalidateQueries');
    initServiceStatus();
    useServiceStatus.setState({ status: 'unavailable' });
  });

  afterEach(() => {
    jest.useRealTimers();
    jest.restoreAllMocks();
    useServiceStatus.setState({ status: 'available' });
  });

  it('checks right away, then 1 second after the previous check ends', async () => {
    fetchMock.mockImplementation(async () => json(503, {}));
    await renderReconnect();

    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(new URL(fetchMock.mock.calls[0][0]).pathname).toBe('/v1/app/config');
    await advance(999);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    await advance(1);
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it('cancels a hanging check after 3 seconds and never runs two at once', async () => {
    fetchMock.mockImplementation(hang);
    await renderReconnect();

    await advance(2999);
    expect(inFlight).toBe(1);
    await advance(1);
    expect(inFlight).toBe(0);
    await advance(999);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    await advance(1);
    expect(fetchMock).toHaveBeenCalledTimes(2);
    await advance(20_000);
    expect(maxInFlight).toBe(1);
  });

  it('marks the service available, reloads queries and stops checking', async () => {
    fetchMock.mockImplementation(async () => json(200, {}));
    await renderReconnect();

    expect(useServiceStatus.getState().status).toBe('available');
    expect(invalidate).toHaveBeenCalledTimes(1);
    await advance(10_000);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('pauses in the background and checks right away when back', async () => {
    fetchMock.mockImplementation(async () => json(503, {}));
    await renderReconnect();

    await changeAppState('background');
    await advance(10_000);
    expect(fetchMock).toHaveBeenCalledTimes(1);

    await changeAppState('active');
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it('cancels the running check in the background', async () => {
    fetchMock.mockImplementation(hang);
    await renderReconnect();

    await changeAppState('background');
    expect(inFlight).toBe(0);
    await advance(10_000);
    expect(fetchMock).toHaveBeenCalledTimes(1);

    await changeAppState('active');
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it('does not start a second check when becoming active during one', async () => {
    fetchMock.mockImplementation(hang);
    await renderReconnect();

    await changeAppState('inactive');
    await changeAppState('active');

    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('does not check while available', async () => {
    useServiceStatus.setState({ status: 'available' });
    await renderReconnect();

    await advance(10_000);
    expect(fetchMock).not.toHaveBeenCalled();
  });
});

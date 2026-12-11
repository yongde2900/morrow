jest.mock('expo-secure-store', () => ({
  getItemAsync: jest.fn(async () => null),
  setItemAsync: jest.fn(async () => undefined),
  deleteItemAsync: jest.fn(async () => undefined),
}));

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react-native';
import type { ReactNode } from 'react';

import { useAuthStore } from '../store';
import { useSignIn, useSignOut } from './useAuthActions';
import { useClearQueryCacheOnSignOut } from './useClearQueryCacheOnSignOut';

const json = (status: number, body?: unknown) =>
  new Response(body === undefined ? null : JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const wrapper = ({ children }: { children: ReactNode }) => (
  <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false, gcTime: 0 } } })}>{children}</QueryClientProvider>
);

describe('auth actions', () => {
  beforeEach(() => {
    useAuthStore.setState({ status: 'signedOut', token: null });
  });

  it('useSignIn stores the token on success', async () => {
    global.fetch = jest.fn().mockResolvedValue(
      json(200, { token: 'tok-9', user: { id: '1', email: 'amy@example.com', createdAt: '2026-12-09T00:00:00Z', isDesigner: false } }),
    );
    const { result } = await renderHook(() => useSignIn(), { wrapper });

    await act(async () => result.current.mutate({ data: { email: 'amy@example.com', password: 'correct-horse' } }));

    await waitFor(() => expect(useAuthStore.getState()).toMatchObject({ status: 'signedIn', token: 'tok-9' }));
  });

  it('useSignIn exposes the ApiError on failure and stays signed out', async () => {
    global.fetch = jest.fn().mockResolvedValue(json(401, { code: 'INVALID_CREDENTIALS', title: 'x', status: 401 }));
    const { result } = await renderHook(() => useSignIn(), { wrapper });

    await act(async () => result.current.mutate({ data: { email: 'amy@example.com', password: 'wrong' } }));

    await waitFor(() => expect(result.current.error).toMatchObject({ code: 'INVALID_CREDENTIALS' }));
    expect(useAuthStore.getState().status).toBe('signedOut');
  });

  it('useSignOut clears the token even when the server call fails', async () => {
    useAuthStore.setState({ status: 'signedIn', token: 'tok-1' });
    global.fetch = jest.fn().mockRejectedValue(new TypeError('Network request failed'));
    const client = new QueryClient({ defaultOptions: { mutations: { retry: false, gcTime: 0 }, queries: { gcTime: Infinity } } });
    client.setQueryData(['/v1/me'], { status: 200, data: { email: 'a@example.com', isDesigner: false } });
    const clientWrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    );
    const { result } = await renderHook(
      () => {
        useClearQueryCacheOnSignOut();
        return useSignOut();
      },
      { wrapper: clientWrapper },
    );

    await act(async () => result.current());

    await waitFor(() => expect(useAuthStore.getState()).toMatchObject({ status: 'signedOut', token: null }));
    await waitFor(() => expect(client.getQueryData(['/v1/me'])).toBeUndefined());
  });
});

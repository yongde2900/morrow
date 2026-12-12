jest.mock('expo-secure-store', () => ({
  getItemAsync: jest.fn(async () => null),
  setItemAsync: jest.fn(async () => undefined),
  deleteItemAsync: jest.fn(async () => undefined),
}));

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react-native';
import * as SecureStore from 'expo-secure-store';
import type { ReactNode } from 'react';

import { usePendingDeletion } from '../pendingDeletion';
import { useAuthStore } from '../store';
import { useCancelAccountDeletion, useRequestAccountDeletion, useSignIn, useSignOut } from './useAuthActions';
import { useClearQueryCacheOnSignOut } from './useClearQueryCacheOnSignOut';

const json = (status: number, body?: unknown) =>
  new Response(body === undefined ? null : JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const wrapper = ({ children }: { children: ReactNode }) => (
  <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false, gcTime: 0 } } })}>{children}</QueryClientProvider>
);

describe('auth actions', () => {
  beforeEach(() => {
    useAuthStore.setState({ status: 'signedOut', token: null });
    usePendingDeletion.setState({ pending: null });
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

  it('useSignIn keeps the cancel token in memory when the account is pending deletion', async () => {
    global.fetch = jest.fn().mockResolvedValue(
      json(403, {
        code: 'ACCOUNT_PENDING_DELETION',
        title: 'x',
        status: 403,
        deletionScheduledAt: '2026-12-25T03:00:00Z',
        deletionCancelToken: 'cancel-1',
      }),
    );
    const { result } = await renderHook(() => useSignIn(), { wrapper });

    await act(async () => result.current.mutate({ data: { email: 'amy@example.com', password: 'correct-horse' } }));

    await waitFor(() =>
      expect(usePendingDeletion.getState().pending).toEqual({ scheduledAt: '2026-12-25T03:00:00Z', cancelToken: 'cancel-1' }),
    );
    expect(useAuthStore.getState()).toMatchObject({ status: 'signedOut', token: null });
    expect(SecureStore.setItemAsync).not.toHaveBeenCalledWith(expect.anything(), 'cancel-1');
  });

  it.each([
    ['the scheduled time', { deletionCancelToken: 'cancel-1' }],
    ['the cancel token', { deletionScheduledAt: '2026-12-25T03:00:00Z' }],
  ])('useSignIn ignores a pending deletion problem without %s', async (_, fields) => {
    global.fetch = jest.fn().mockResolvedValue(json(403, { code: 'ACCOUNT_PENDING_DELETION', title: 'x', status: 403, ...fields }));
    const { result } = await renderHook(() => useSignIn(), { wrapper });

    await act(async () => result.current.mutate({ data: { email: 'amy@example.com', password: 'correct-horse' } }));

    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(usePendingDeletion.getState().pending).toBeNull();
  });

  it('useRequestAccountDeletion signs out on success', async () => {
    useAuthStore.setState({ status: 'signedIn', token: 'tok-1' });
    global.fetch = jest.fn().mockResolvedValue(json(200, { scheduledAt: '2026-12-25T03:00:00Z' }));
    const { result } = await renderHook(() => useRequestAccountDeletion(), { wrapper });

    await act(async () => result.current.mutate({ data: { password: 'correct-horse' } }));

    await waitFor(() => expect(useAuthStore.getState()).toMatchObject({ status: 'signedOut', token: null }));
  });

  it('useRequestAccountDeletion stays signed in on a wrong password', async () => {
    useAuthStore.setState({ status: 'signedIn', token: 'tok-1' });
    global.fetch = jest.fn().mockResolvedValue(json(422, { code: 'INVALID_PASSWORD', title: 'x', status: 422 }));
    const { result } = await renderHook(() => useRequestAccountDeletion(), { wrapper });

    await act(async () => result.current.mutate({ data: { password: 'wrong' } }));

    await waitFor(() => expect(result.current.error).toMatchObject({ code: 'INVALID_PASSWORD' }));
    expect(useAuthStore.getState()).toMatchObject({ status: 'signedIn', token: 'tok-1' });
  });

  it('useCancelAccountDeletion signs in and forgets the pending deletion', async () => {
    usePendingDeletion.setState({ pending: { scheduledAt: '2026-12-25T03:00:00Z', cancelToken: 'cancel-1' } });
    global.fetch = jest.fn().mockResolvedValue(
      json(200, { token: 'tok-2', user: { id: '1', email: 'amy@example.com', createdAt: '2026-12-09T00:00:00Z', isDesigner: false } }),
    );
    const { result } = await renderHook(() => useCancelAccountDeletion(), { wrapper });

    await act(async () => result.current.mutate({ data: { cancelToken: 'cancel-1' } }));

    await waitFor(() => expect(useAuthStore.getState()).toMatchObject({ status: 'signedIn', token: 'tok-2' }));
    await waitFor(() => expect(usePendingDeletion.getState().pending).toBeNull());
  });

  it('useCancelAccountDeletion stays signed out on an invalid cancel token', async () => {
    global.fetch = jest.fn().mockResolvedValue(json(401, { code: 'INVALID_CANCEL_TOKEN', title: 'x', status: 401 }));
    const { result } = await renderHook(() => useCancelAccountDeletion(), { wrapper });

    await act(async () => result.current.mutate({ data: { cancelToken: 'old' } }));

    await waitFor(() => expect(result.current.error).toMatchObject({ code: 'INVALID_CANCEL_TOKEN' }));
    expect(useAuthStore.getState().status).toBe('signedOut');
  });
});

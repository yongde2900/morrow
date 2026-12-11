const mockSecureStore = new Map<string, string>();

jest.mock('expo-secure-store', () => ({
  getItemAsync: jest.fn(async (key: string) => mockSecureStore.get(key) ?? null),
  setItemAsync: jest.fn(async (key: string, value: string) => {
    mockSecureStore.set(key, value);
  }),
  deleteItemAsync: jest.fn(async (key: string) => {
    mockSecureStore.delete(key);
  }),
}));

import * as SecureStore from 'expo-secure-store';

import { fetcher } from '@/api/fetcher';

import { initAuth, useAuthStore } from './store';

describe('auth store', () => {
  beforeEach(() => {
    mockSecureStore.clear();
    useAuthStore.setState({ status: 'loading', token: null });
  });

  it('starts signed out when secure-store has no token', async () => {
    await useAuthStore.getState().hydrate();
    expect(useAuthStore.getState()).toMatchObject({ status: 'signedOut', token: null });
  });

  it('signIn persists the token and hydrate restores it', async () => {
    await useAuthStore.getState().signIn('tok-1');
    expect(useAuthStore.getState()).toMatchObject({ status: 'signedIn', token: 'tok-1' });

    useAuthStore.setState({ status: 'loading', token: null });
    await useAuthStore.getState().hydrate();
    expect(useAuthStore.getState()).toMatchObject({ status: 'signedIn', token: 'tok-1' });
  });

  it('signOut removes the token', async () => {
    await useAuthStore.getState().signIn('tok-1');
    await useAuthStore.getState().signOut();
    expect(useAuthStore.getState()).toMatchObject({ status: 'signedOut', token: null });
    expect(mockSecureStore.size).toBe(0);
  });

  it('treats an unreadable secure-store as signed out', async () => {
    jest.mocked(SecureStore.getItemAsync).mockRejectedValueOnce(new Error('could not decrypt'));
    await useAuthStore.getState().hydrate();
    expect(useAuthStore.getState()).toMatchObject({ status: 'signedOut', token: null });
  });

  it('signs out even when deleting the token fails', async () => {
    await useAuthStore.getState().signIn('tok-1');
    jest.mocked(SecureStore.deleteItemAsync).mockRejectedValueOnce(new Error('keychain locked'));
    await useAuthStore.getState().signOut();
    expect(useAuthStore.getState()).toMatchObject({ status: 'signedOut', token: null });
  });

  it('initAuth feeds the token to the fetcher and signs out on UNAUTHENTICATED', async () => {
    const fetchMock = jest.fn().mockResolvedValue(
      new Response(JSON.stringify({ code: 'UNAUTHENTICATED', title: 'x', status: 401 }), { status: 401 }),
    );
    global.fetch = fetchMock;
    initAuth();
    await useAuthStore.getState().signIn('tok-1');

    await expect(fetcher('/v1/me')).rejects.toMatchObject({ code: 'UNAUTHENTICATED' });

    expect(new Headers(fetchMock.mock.calls[0][1].headers).get('Authorization')).toBe('Bearer tok-1');
    await new Promise((resolve) => setImmediate(resolve));
    expect(useAuthStore.getState()).toMatchObject({ status: 'signedOut', token: null });
  });
});

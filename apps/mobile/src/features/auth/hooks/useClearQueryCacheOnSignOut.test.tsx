jest.mock('expo-secure-store', () => ({
  getItemAsync: jest.fn(async () => null),
  setItemAsync: jest.fn(async () => undefined),
  deleteItemAsync: jest.fn(async () => undefined),
}));

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook } from '@testing-library/react-native';
import type { ReactNode } from 'react';

import { useAuthStore } from '../store';
import { useClearQueryCacheOnSignOut } from './useClearQueryCacheOnSignOut';

describe('useClearQueryCacheOnSignOut', () => {
  beforeEach(() => {
    useAuthStore.setState({ status: 'signedIn', token: 'tok-1' });
  });

  it('clears cached queries when the store signs out', async () => {
    const client = new QueryClient({ defaultOptions: { queries: { gcTime: Infinity } } });
    client.setQueryData(['/v1/me'], { status: 200, data: { email: 'a@example.com', isDesigner: false } });
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    );
    await renderHook(() => useClearQueryCacheOnSignOut(), { wrapper });
    expect(client.getQueryData(['/v1/me'])).toBeDefined();

    await act(async () => {
      await useAuthStore.getState().signOut();
    });

    expect(client.getQueryData(['/v1/me'])).toBeUndefined();
  });
});

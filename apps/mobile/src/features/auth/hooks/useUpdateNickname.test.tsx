import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react-native';
import type { ReactNode } from 'react';

import { getGetMeQueryKey } from '@/api/gen/endpoints/auth/auth';

import { useUpdateNickname } from './useUpdateNickname';

const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
const user = { id: 'u1', email: 'amy@example.com', nickname: '小美', createdAt: '2026-12-09T00:00:00Z', isDesigner: false };

describe('useUpdateNickname', () => {
  it('puts the updated user into the /v1/me cache', async () => {
    global.fetch = jest.fn().mockResolvedValue(json(200, user));
    const client = new QueryClient({ defaultOptions: { mutations: { retry: false } } });
    client.setQueryData(getGetMeQueryKey(), { status: 200, data: { ...user, nickname: 'Amy' } });
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>;
    const { result } = await renderHook(() => useUpdateNickname(), { wrapper });

    await act(async () => result.current.mutate({ data: { nickname: '小美' } }));

    await waitFor(() => expect(client.getQueryData(getGetMeQueryKey())).toMatchObject({ status: 200, data: { nickname: '小美' } }));
    expect(global.fetch).toHaveBeenCalledWith(expect.stringContaining('/v1/me'), expect.objectContaining({ method: 'PATCH' }));
  });
});

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react-native';
import type { ReactNode } from 'react';

import { useMyDesignerApplication, useSubmitDesignerApplication } from './useDesignerApplication';

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const makeClient = () =>
  new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: Infinity }, mutations: { retry: false, gcTime: 0 } } });

const wrapperFor = (client: QueryClient) =>
  function Wrapper({ children }: { children: ReactNode }) {
    return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
  };

const input = { displayName: 'Amy', shopName: 'Mori Hair', instagram: 'amy', skills: ['hair' as const] };
const application = { id: 'a1', status: 'pending', ...input, createdAt: '2026-12-11T00:00:00Z' };

describe('designer application hooks', () => {
  it('returns undefined while loading, then the application', async () => {
    global.fetch = jest.fn().mockResolvedValue(json(200, { application }));
    const { result } = await renderHook(() => useMyDesignerApplication(), { wrapper: wrapperFor(makeClient()) });

    await waitFor(() => expect(result.current.application).toEqual(application));
    expect(result.current.isLoading).toBe(false);
  });

  it('returns null when the user never applied, and refetches on demand', async () => {
    global.fetch = jest.fn().mockImplementation(async () => json(200, { application: null }));
    const { result } = await renderHook(() => useMyDesignerApplication(), { wrapper: wrapperFor(makeClient()) });

    await waitFor(() => expect(result.current.application).toBeNull());
    await act(async () => result.current.refetch());

    await waitFor(() => expect(global.fetch).toHaveBeenCalledTimes(2));
  });

  it('returns undefined when the request fails', async () => {
    global.fetch = jest.fn().mockRejectedValue(new TypeError('Network request failed'));
    const { result } = await renderHook(() => useMyDesignerApplication(), { wrapper: wrapperFor(makeClient()) });

    await waitFor(() => expect(result.current.isLoading).toBe(false));
    expect(result.current.application).toBeUndefined();
  });

  it('invalidates the application and the user after submitting', async () => {
    global.fetch = jest.fn().mockResolvedValue(json(201, application));
    const client = makeClient();
    client.setQueryData(['/v1/me/designer-application'], { status: 200, data: { application: null } });
    client.setQueryData(['/v1/me'], { status: 200, data: {} });
    const { result } = await renderHook(() => useSubmitDesignerApplication(), { wrapper: wrapperFor(client) });

    await act(async () => result.current.mutate({ data: input }));

    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(client.getQueryState(['/v1/me/designer-application'])?.isInvalidated).toBe(true);
    expect(client.getQueryState(['/v1/me'])?.isInvalidated).toBe(true);
  });

  it('exposes the ApiError when submitting fails', async () => {
    global.fetch = jest.fn().mockResolvedValue(json(409, { code: 'APPLICATION_PENDING', title: 'x', status: 409 }));
    const { result } = await renderHook(() => useSubmitDesignerApplication(), { wrapper: wrapperFor(makeClient()) });

    await act(async () => result.current.mutate({ data: input }));

    await waitFor(() => expect(result.current.error).toMatchObject({ code: 'APPLICATION_PENDING' }));
  });
});

import { ApiError, configureFetcher, fetcher } from './fetcher';

const jsonResponse = (status: number, body?: unknown) =>
  new Response(body === undefined ? null : JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });

describe('fetcher', () => {
  const fetchMock = jest.fn();
  const onUnauthorized = jest.fn();
  let token: string | null = null;
  const originalFetch = global.fetch;

  afterAll(() => {
    global.fetch = originalFetch;
  });

  beforeEach(() => {
    fetchMock.mockReset();
    onUnauthorized.mockReset();
    token = null;
    global.fetch = fetchMock;
    configureFetcher({ getToken: () => token, onUnauthorized });
  });

  it('returns data, status and headers on success', async () => {
    fetchMock.mockResolvedValue(jsonResponse(200, { ok: true }));
    const res = await fetcher<{ data: unknown; status: number }>('/v1/me');
    expect(res.status).toBe(200);
    expect(res.data).toEqual({ ok: true });
  });

  it('sends the bearer token when there is one', async () => {
    token = 'tok-123';
    fetchMock.mockResolvedValue(jsonResponse(200, {}));
    await fetcher('/v1/me', { headers: { 'Content-Type': 'application/json' } });
    const headers = new Headers(fetchMock.mock.calls[0][1].headers);
    expect(headers.get('Authorization')).toBe('Bearer tok-123');
    expect(headers.get('Content-Type')).toBe('application/json');
  });

  it('sends no Authorization header without a token', async () => {
    fetchMock.mockResolvedValue(jsonResponse(200, {}));
    await fetcher('/v1/app/config');
    const headers = new Headers(fetchMock.mock.calls[0][1].headers);
    expect(headers.has('Authorization')).toBe(false);
  });

  it('throws ApiError with the problem code on non-2xx', async () => {
    fetchMock.mockResolvedValue(jsonResponse(409, { code: 'EMAIL_TAKEN', title: 'taken', status: 409 }));
    await expect(fetcher('/v1/auth/register')).rejects.toMatchObject({ status: 409, code: 'EMAIL_TAKEN' });
    await expect(fetcher('/v1/auth/register')).rejects.toBeInstanceOf(ApiError);
  });

  it('handles 204 without a body', async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 204 }));
    const res = await fetcher<{ data: unknown; status: number }>('/v1/auth/logout');
    expect(res.status).toBe(204);
    expect(res.data).toBeUndefined();
  });

  it('calls onUnauthorized when a signed-in request gets UNAUTHENTICATED', async () => {
    token = 'expired';
    fetchMock.mockResolvedValue(jsonResponse(401, { code: 'UNAUTHENTICATED', title: 'x', status: 401 }));
    await expect(fetcher('/v1/me')).rejects.toBeInstanceOf(ApiError);
    expect(onUnauthorized).toHaveBeenCalledTimes(1);
  });

  it('does not sign out on other 401 codes such as a wrong password', async () => {
    fetchMock.mockResolvedValue(jsonResponse(401, { code: 'INVALID_CREDENTIALS', title: 'x', status: 401 }));
    await expect(fetcher('/v1/auth/login')).rejects.toMatchObject({ code: 'INVALID_CREDENTIALS' });
    expect(onUnauthorized).not.toHaveBeenCalled();
  });

  it('ignores UNAUTHENTICATED for a token that is no longer current', async () => {
    token = 'old';
    fetchMock.mockImplementation(async () => {
      token = 'new';
      return jsonResponse(401, { code: 'UNAUTHENTICATED', title: 'x', status: 401 });
    });
    await expect(fetcher('/v1/me')).rejects.toMatchObject({ code: 'UNAUTHENTICATED' });
    expect(onUnauthorized).not.toHaveBeenCalled();
  });

  it('uses UNKNOWN when the error body is not a problem', async () => {
    fetchMock.mockResolvedValue(new Response('oops', { status: 502 }));
    await expect(fetcher('/v1/me')).rejects.toMatchObject({ status: 502, code: 'UNKNOWN' });
  });

  it('carries the parsed problem body', async () => {
    const problem = { code: 'ACCOUNT_PENDING_DELETION', title: 'x', status: 403, deletionCancelToken: 'c-1' };
    fetchMock.mockResolvedValue(jsonResponse(403, problem));
    await expect(fetcher('/v1/auth/login')).rejects.toMatchObject({ problem });
  });

  it('leaves problem undefined when the body is not an object', async () => {
    fetchMock.mockResolvedValue(new Response('oops', { status: 502 }));
    await expect(fetcher('/v1/me')).rejects.toHaveProperty('problem', undefined);
  });
});

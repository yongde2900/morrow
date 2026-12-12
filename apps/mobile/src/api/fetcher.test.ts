import { ApiError, configureFetcher, fetcher, ServiceUnavailableError } from './fetcher';

const jsonResponse = (status: number, body?: unknown) =>
  new Response(body === undefined ? null : JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });

describe('fetcher', () => {
  const fetchMock = jest.fn();
  const onUnauthorized = jest.fn();
  const onServiceUnavailable = jest.fn();
  let token: string | null = null;
  const originalFetch = global.fetch;

  afterAll(() => {
    global.fetch = originalFetch;
  });

  beforeEach(() => {
    fetchMock.mockReset();
    onUnauthorized.mockReset();
    onServiceUnavailable.mockReset();
    token = null;
    global.fetch = fetchMock;
    configureFetcher({ getToken: () => token, onUnauthorized, onServiceUnavailable });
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
    fetchMock.mockResolvedValue(new Response('oops', { status: 500 }));
    await expect(fetcher('/v1/me')).rejects.toMatchObject({ status: 500, code: 'UNKNOWN' });
  });

  it('carries the parsed problem body', async () => {
    const problem = { code: 'ACCOUNT_PENDING_DELETION', title: 'x', status: 403, deletionCancelToken: 'c-1' };
    fetchMock.mockResolvedValue(jsonResponse(403, problem));
    await expect(fetcher('/v1/auth/login')).rejects.toMatchObject({ problem });
  });

  it('leaves problem undefined when the body is not an object', async () => {
    fetchMock.mockResolvedValue(new Response('oops', { status: 500 }));
    await expect(fetcher('/v1/me')).rejects.toHaveProperty('problem', undefined);
  });

  // hangUntilAborted 模擬永遠沒有回應的請求，只在 signal abort 時 reject。
  const hangUntilAborted = (_url: string, init: RequestInit) =>
    new Promise<Response>((_resolve, reject) => {
      const abort = () => reject(Object.assign(new Error('Aborted'), { name: 'AbortError' }));
      if (init.signal?.aborted) {
        abort();
      }
      init.signal?.addEventListener('abort', abort);
    });

  it('reports the service as unavailable when fetch throws', async () => {
    fetchMock.mockRejectedValue(new TypeError('Network request failed'));
    await expect(fetcher('/v1/me')).rejects.toBeInstanceOf(ServiceUnavailableError);
    expect(onServiceUnavailable).toHaveBeenCalledTimes(1);
  });

  it.each([502, 503, 504])('reports the service as unavailable on status %i', async (status) => {
    fetchMock.mockResolvedValue(new Response('<html>bad gateway</html>', { status }));
    await expect(fetcher('/v1/me')).rejects.toBeInstanceOf(ServiceUnavailableError);
    expect(onServiceUnavailable).toHaveBeenCalledTimes(1);
  });

  it('treats 500 as an ordinary API error', async () => {
    fetchMock.mockResolvedValue(jsonResponse(500, { code: 'INTERNAL', title: 'x', status: 500 }));
    const error = await fetcher('/v1/me').catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiError);
    expect(error).toMatchObject({ code: 'INTERNAL' });
    expect(onServiceUnavailable).not.toHaveBeenCalled();
  });

  describe('timeout', () => {
    beforeEach(() => jest.useFakeTimers());
    afterEach(() => jest.useRealTimers());

    it('gives up after 10 seconds without a response', async () => {
      fetchMock.mockImplementation(hangUntilAborted);
      let error: unknown;
      fetcher('/v1/me').catch((e: unknown) => {
        error = e;
      });
      await jest.advanceTimersByTimeAsync(9999);
      expect(error).toBeUndefined();
      await jest.advanceTimersByTimeAsync(1);
      expect(error).toBeInstanceOf(ServiceUnavailableError);
      expect(onServiceUnavailable).toHaveBeenCalledTimes(1);
    });

    it('also gives up when the body never arrives', async () => {
      fetchMock.mockImplementation(async (_url: string, init: RequestInit) => ({
        ok: true,
        status: 200,
        json: () => hangUntilAborted(_url, init),
      }));
      let error: unknown;
      fetcher('/v1/me').catch((e: unknown) => {
        error = e;
      });
      await jest.advanceTimersByTimeAsync(10000);
      expect(error).toBeInstanceOf(ServiceUnavailableError);
      expect(onServiceUnavailable).toHaveBeenCalledTimes(1);
    });

    it('clears the timer once the request settles', async () => {
      fetchMock.mockResolvedValueOnce(jsonResponse(200, {})).mockRejectedValueOnce(new TypeError('x'));
      await fetcher('/v1/me');
      await fetcher('/v1/me').catch(() => {});
      expect(jest.getTimerCount()).toBe(0);
    });
  });

  it.each([
    ['during the request', false],
    ['before the request', true],
  ])('keeps the AbortError when the caller cancels %s', async (_name, abortFirst) => {
    fetchMock.mockImplementation(hangUntilAborted);
    const controller = new AbortController();
    if (abortFirst) {
      controller.abort();
    }
    const request = fetcher('/v1/me', { signal: controller.signal }).catch((e: unknown) => e);
    controller.abort();
    const error = await request;
    expect(error).toMatchObject({ name: 'AbortError' });
    expect(error).not.toBeInstanceOf(ServiceUnavailableError);
    expect(onServiceUnavailable).not.toHaveBeenCalled();
  });

  it('keeps the other hooks when only some are configured', async () => {
    token = 'tok-123';
    const replaced = jest.fn();
    configureFetcher({ onServiceUnavailable: replaced });
    fetchMock.mockResolvedValue(jsonResponse(401, { code: 'UNAUTHENTICATED', title: 'x', status: 401 }));
    await expect(fetcher('/v1/me')).rejects.toBeInstanceOf(ApiError);
    expect(new Headers(fetchMock.mock.calls[0][1].headers).get('Authorization')).toBe('Bearer tok-123');
    expect(onUnauthorized).toHaveBeenCalledTimes(1);
  });
});

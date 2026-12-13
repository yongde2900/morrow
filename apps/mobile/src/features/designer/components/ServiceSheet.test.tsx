import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react-native';

import type { DesignerService } from '@/api/gen/models';

import { ServiceSheet } from './ServiceSheet';

jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const json = (status: number, body?: unknown) => new Response(body === undefined ? null : JSON.stringify(body), { status });

const service: DesignerService = { id: 's1', name: '染髮', durationMinutes: 150, price: 3200, priceIsStarting: true };

// 走真的 hooks 和 fetcher，只換掉 fetch。
let respond: () => Promise<Response>;
const originalFetch = global.fetch;
beforeEach(() => {
  respond = async () => json(200, service);
  global.fetch = jest.fn(() => respond()) as unknown as typeof fetch;
});
afterAll(() => {
  global.fetch = originalFetch;
});

const renderSheet = async (props: { service?: DesignerService } = {}) => {
  const client = new QueryClient({ defaultOptions: { queries: { gcTime: Infinity }, mutations: { retry: false, gcTime: 0 } } });
  client.setQueryData(['/v1/me'], { status: 200, data: { id: 'u1' } });
  client.setQueryData(['/v1/designers/u1'], {});
  client.setQueryData(['/v1/designers/u2'], {});
  const onClose = jest.fn();
  await render(
    <QueryClientProvider client={client}>
      <ServiceSheet {...props} onClose={onClose} />
    </QueryClientProvider>,
  );
  return { client, onClose };
};

const type = (label: string, value: string) => fireEvent.changeText(screen.getByLabelText(label), value);
const press = (name: string) => fireEvent.press(screen.getByRole('button', { name }));
const request = () => {
  const [url, init] = jest.mocked(global.fetch).mock.calls[0];
  return { path: new URL(String(url)).pathname, method: init?.method, body: init?.body ? JSON.parse(init.body as string) : undefined };
};

describe('ServiceSheet', () => {
  it('creates a service without a duration when it is left blank', async () => {
    const { client, onClose } = await renderSheet();
    expect(screen.getByText('新增服務')).toBeTruthy();
    expect(screen.queryByRole('button', { name: '刪除這個服務' })).toBeNull();

    await type('服務名稱', '剪髮');
    await type('價格（NT$）', '800');
    await press('儲存');

    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(request()).toEqual({ path: '/v1/me/designer/services', method: 'POST', body: { name: '剪髮', price: 800, priceIsStarting: false } });
    expect(client.getQueryState(['/v1/designers/u1'])?.isInvalidated).toBe(true);
    expect(client.getQueryState(['/v1/designers/u2'])?.isInvalidated).toBe(false);
  });

  it('prefills the service and replaces it', async () => {
    const { onClose } = await renderSheet({ service });
    expect(screen.getByText('編輯服務')).toBeTruthy();
    expect(screen.getByLabelText('服務名稱').props.value).toBe('染髮');
    expect(screen.getByLabelText('時間（分鐘，選填）').props.value).toBe('150');
    expect(screen.getByLabelText('價格（NT$）').props.value).toBe('3200');
    const starting = screen.getByRole('checkbox', { name: '價格會依髮長或狀況增加，顯示為「起」' });
    expect(starting.props.accessibilityState.checked).toBe(true);

    await fireEvent.press(starting);
    await type('時間（分鐘，選填）', '90');
    await press('儲存');

    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(request()).toEqual({
      path: '/v1/me/designer/services/s1',
      method: 'PUT',
      body: { name: '染髮', durationMinutes: 90, price: 3200, priceIsStarting: false },
    });
  });

  it('asks before deleting', async () => {
    respond = async () => json(204);
    const { client, onClose } = await renderSheet({ service });

    await press('刪除這個服務');
    expect(screen.getByText('要刪除這個服務嗎？')).toBeTruthy();
    expect(global.fetch).not.toHaveBeenCalled();
    await press('取消');
    expect(screen.queryByText('要刪除這個服務嗎？')).toBeNull();

    await press('刪除這個服務');
    await press('刪除');

    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(request()).toEqual({ path: '/v1/me/designer/services/s1', method: 'DELETE', body: undefined });
    expect(client.getQueryState(['/v1/designers/u1'])?.isInvalidated).toBe(true);
  });

  it('closes without saving', async () => {
    const { onClose } = await renderSheet({ service });

    await press('關閉');

    expect(onClose).toHaveBeenCalled();
    expect(global.fetch).not.toHaveBeenCalled();
  });

  it('checks the fields before sending', async () => {
    await renderSheet();

    await type('時間（分鐘，選填）', '3');
    await press('儲存');

    expect(screen.getByText('服務名稱需要 1 到 40 個字')).toBeTruthy();
    expect(screen.getByText('時間需要 5 到 600 分鐘')).toBeTruthy();
    expect(screen.getByText('價格需要 0 到 1,000,000')).toBeTruthy();
    expect(global.fetch).not.toHaveBeenCalled();
  });

  it.each([
    ['INVALID_SERVICE_NAME', 422, '服務名稱需要 1 到 40 個字'],
    ['INVALID_SERVICE_DURATION', 422, '時間需要 5 到 600 分鐘'],
    ['INVALID_SERVICE_PRICE', 422, '價格需要 0 到 1,000,000'],
    ['TOO_MANY_SERVICES', 409, '最多 30 個服務項目'],
  ])('shows the message for %s', async (code, status, message) => {
    respond = async () => json(status, { code, title: 'x' });
    const { onClose } = await renderSheet({ service });

    await press('儲存');

    expect(await screen.findByText(message)).toBeTruthy();
    expect(onClose).not.toHaveBeenCalled();
  });

  it('says so when deleting fails', async () => {
    respond = async () => json(500, { code: 'INTERNAL', title: 'x' });
    const { onClose } = await renderSheet({ service });

    await press('刪除這個服務');
    await press('刪除');

    expect(await screen.findByRole('alert')).toHaveTextContent('發生錯誤，請稍後再試');
    expect(onClose).not.toHaveBeenCalled();
  });
});

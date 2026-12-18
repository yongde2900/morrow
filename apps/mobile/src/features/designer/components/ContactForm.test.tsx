import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react-native';
import { Keyboard, ScrollView, TextInput } from 'react-native';

import type { DesignerContact } from '@/api/gen/models';

import { ContactForm } from './ContactForm';

jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status });

// 走真的 hooks 和 fetcher，只換掉 fetch。
let respond: () => Promise<Response>;
const originalFetch = global.fetch;
beforeEach(() => {
  respond = async () => json(200, {});
  global.fetch = jest.fn(() => respond()) as unknown as typeof fetch;
});
afterAll(() => {
  global.fetch = originalFetch;
});

const renderForm = async (initial: DesignerContact = {}) => {
  const client = new QueryClient({ defaultOptions: { queries: { gcTime: Infinity }, mutations: { retry: false, gcTime: 0 } } });
  client.setQueryData(['/v1/designers/u1'], {});
  client.setQueryData(['/v1/designers/u2'], {});
  client.setQueryData(['/v1/me'], { status: 200, data: { id: 'u1' } });
  const onSaved = jest.fn();
  await render(
    <QueryClientProvider client={client}>
      <ContactForm initial={initial} onSaved={onSaved} />
    </QueryClientProvider>,
  );
  return { client, onSaved };
};

const type = (label: string, value: string) => fireEvent.changeText(screen.getByLabelText(label), value);
const save = () => fireEvent.press(screen.getByRole('button', { name: '儲存' }));

// 從欄位往上找到包住它的 ScrollView。
type Node = ReturnType<typeof screen.getByLabelText>;
const scrollViewOf = (element: Node) => {
  let node: Node | null = element;
  while (node && String(node.type) !== 'RCTScrollView') {
    node = node.parent;
  }
  return node!;
};

describe('ContactForm', () => {
  afterEach(() => jest.restoreAllMocks());

  it('shows the copy and the current values', async () => {
    await renderForm({ lineId: 'amber.mori', instagram: 'amber', phone: '0912345678', bookingUrl: 'https://example.com' });

    expect(screen.getByText('聯繫方式')).toBeTruthy();
    expect(screen.getByText('顧客會在你的設計師頁看到這些聯繫方式，沒填的不會顯示。')).toBeTruthy();
    expect(screen.getByLabelText('LINE ID').props.value).toBe('amber.mori');
    expect(screen.getByLabelText('Instagram 帳號').props.value).toBe('amber');
    expect(screen.getByLabelText('電話').props.value).toBe('0912345678');
    expect(screen.getByLabelText('外部預約連結').props.value).toBe('https://example.com');
    expect(screen.getByPlaceholderText('例如 0912345678 或 02-23456789')).toBeTruthy();
    expect(screen.getByPlaceholderText('https://')).toBeTruthy();
  });

  it('checks the format before sending', async () => {
    const { onSaved } = await renderForm();

    await type('LINE ID', 'abc');
    await type('電話', '1234567');
    await type('外部預約連結', 'http://x.com');
    await save();

    expect(screen.getByText('LINE ID 格式不正確')).toBeTruthy();
    expect(screen.getByText('電話格式不正確')).toBeTruthy();
    expect(screen.getByText('請輸入 https:// 開頭的網址')).toBeTruthy();
    expect(global.fetch).not.toHaveBeenCalled();
    expect(onSaved).not.toHaveBeenCalled();
  });

  it('saves all four fields, invalidates only the own designer page and reports success', async () => {
    const { client, onSaved } = await renderForm({ instagram: 'amber' });

    await type('LINE ID', 'amber.mori');
    await save();

    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    const [url, init] = jest.mocked(global.fetch).mock.calls[0];
    expect(String(url)).toMatch(/\/v1\/me\/designer\/contact$/);
    expect(init?.method).toBe('PUT');
    expect(JSON.parse(init?.body as string)).toEqual({ lineId: 'amber.mori', instagram: 'amber', phone: '', bookingUrl: '' });
    expect(client.getQueryState(['/v1/designers/u1'])?.isInvalidated).toBe(true);
    expect(client.getQueryState(['/v1/designers/u2'])?.isInvalidated).toBe(false);
    expect(client.getQueryState(['/v1/me'])?.isInvalidated).toBe(false);
  });

  it('shows a server field error under that field, until the next attempt', async () => {
    respond = async () => json(422, { code: 'INVALID_PHONE', title: 'x' });
    const { onSaved } = await renderForm({ phone: '0912345678' });

    await save();

    expect(await screen.findByText('電話格式不正確')).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
    expect(onSaved).not.toHaveBeenCalled();

    await type('電話', '1');
    await type('LINE ID', 'abc');
    await type('電話', '0912345678');
    await save();
    expect(screen.queryByText('電話格式不正確')).toBeNull();
  });

  it('asks to retry when the service is unavailable', async () => {
    respond = async () => {
      throw new TypeError('Network request failed');
    };
    const { onSaved } = await renderForm();

    await save();

    expect(await screen.findByRole('alert')).toHaveTextContent('連線中斷，請再試一次');
    expect(onSaved).not.toHaveBeenCalled();
  });

  it('sends only once while saving', async () => {
    let finish: (res: Response) => void = () => {};
    respond = () => new Promise<Response>((resolve) => (finish = resolve));
    const { onSaved } = await renderForm();

    await save();
    await waitFor(() => expect(screen.getByRole('button', { name: '儲存' }).props.accessibilityState.disabled).toBe(true));
    await fireEvent(screen.getByLabelText('外部預約連結'), 'submitEditing');

    expect(global.fetch).toHaveBeenCalledTimes(1);
    finish(json(200, {}));
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
  });

  it('moves focus along the text fields and saves from the last one', async () => {
    const focus = jest.spyOn(TextInput.prototype, 'focus');
    const { onSaved } = await renderForm();
    const focused = () => focus.mock.contexts.map((c) => (c as unknown as { props: { accessibilityLabel: string } }).props.accessibilityLabel);

    await fireEvent(screen.getByLabelText('LINE ID'), 'submitEditing');
    await fireEvent(screen.getByLabelText('Instagram 帳號'), 'submitEditing');
    expect(focused()).toEqual(['Instagram 帳號', '電話']);

    await fireEvent(screen.getByLabelText('外部預約連結'), 'submitEditing');
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    focus.mockRestore();
  });

  it('lets the system lift the focused field above the keyboard', async () => {
    await renderForm();

    const scroll = scrollViewOf(screen.getByLabelText('LINE ID'));
    expect(scroll.props.automaticallyAdjustKeyboardInsets).toBe(true);
    expect(scroll.props.keyboardDismissMode).toBe('interactive');
  });

  it('does not scroll to the end when the keyboard shows', async () => {
    const scrollToEnd = jest.spyOn(ScrollView.prototype, 'scrollToEnd');
    // jest 裡的 Keyboard 是 mock，沒有 emit：記下註冊的監聽，自己呼叫。
    const listeners: Record<string, (() => void)[]> = {};
    jest.spyOn(Keyboard, 'addListener').mockImplementation(((event: string, listener: () => void) => {
      (listeners[event] ??= []).push(listener);
      return { remove: () => {} };
    }) as never);
    const emit = (event: string) => act(async () => listeners[event]?.forEach((listener) => listener()));
    await renderForm();

    await emit('keyboardWillShow');
    await emit('keyboardDidShow');

    expect(scrollToEnd).not.toHaveBeenCalled();
  });
});

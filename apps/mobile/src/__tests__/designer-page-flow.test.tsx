import { fireEvent, renderRouter, screen, waitFor } from 'expo-router/testing-library';

import { useAuthStore } from '@/features/auth/store';

const mockStorage = new Map<string, string>();

jest.mock('expo-secure-store', () => ({
  getItemAsync: jest.fn(async (key: string) => mockStorage.get(key) ?? null),
  setItemAsync: jest.fn(async (key: string, value: string) => void mockStorage.set(key, value)),
  deleteItemAsync: jest.fn(async (key: string) => void mockStorage.delete(key)),
}));
jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const user = { id: 'u1', email: 'amber@example.com', createdAt: '2026-12-09T00:00:00Z', isDesigner: true };

// 假後端：記住存進去的聯繫方式和服務。
let contact: Record<string, string> = {};
let services: object[] = [];

const fetchMock = jest.fn(async (url: string, init?: RequestInit) => {
  const route = `${init?.method ?? 'GET'} ${new URL(url).pathname}`;
  const body = init?.body ? JSON.parse(init.body as string) : undefined;
  switch (route) {
    case 'GET /v1/me':
      return json(200, user);
    case 'GET /v1/me/designer-application':
      return json(200, { application: null });
    case 'GET /v1/designers/u1':
      return json(200, { userId: 'u1', displayName: 'Amber', skills: ['hair'], ...contact, services });
    case 'PUT /v1/me/designer/contact':
      contact = Object.fromEntries(Object.entries(body as Record<string, string>).filter(([, value]) => value !== ''));
      return json(200, contact);
    case 'POST /v1/me/designer/services': {
      const service = { id: 's1', ...body };
      services = [...services, service];
      return json(201, service);
    }
    default:
      return json(404, { code: 'NOT_FOUND', title: route });
  }
});

const originalFetch = global.fetch;
afterAll(() => {
  global.fetch = originalFetch;
});
beforeEach(() => {
  mockStorage.clear();
  mockStorage.set('morrow.session-token', 'tok-1');
  contact = {};
  services = [];
  global.fetch = fetchMock as unknown as typeof fetch;
  useAuthStore.setState({ status: 'loading', token: null });
});

it('edits the contact details and adds a service from the designer page', async () => {
  await renderRouter('./src/app', { initialUrl: '/me' });

  // /v1/me 載入前按了不做事，等到顯示 email 再按。
  await screen.findByText('已登入：amber@example.com');
  await fireEvent.press(screen.getByRole('button', { name: '我的設計師頁' }));
  expect(await screen.findByText('還沒有聯繫方式')).toBeTruthy();

  await fireEvent.press(screen.getByRole('button', { name: '編輯' }));
  await fireEvent.changeText(await screen.findByLabelText('LINE ID'), 'amber.mori');
  await fireEvent.press(screen.getByRole('button', { name: '儲存' }));

  expect(await screen.findByRole('button', { name: 'LINE' })).toBeTruthy();

  await fireEvent.press(screen.getByRole('tab', { name: '服務價目' }));
  await fireEvent.press(screen.getByRole('button', { name: '管理服務項目' }));
  await fireEvent.press(await screen.findByRole('button', { name: '新增服務' }));
  await fireEvent.changeText(screen.getByLabelText('服務名稱'), '剪髮');
  await fireEvent.changeText(screen.getByLabelText('價格（NT$）'), '800');
  await fireEvent.press(screen.getByRole('button', { name: '儲存' }));

  await waitFor(() => expect(screen.queryByLabelText('服務名稱')).toBeNull());
  expect(await screen.findByRole('button', { name: /^剪髮/ })).toBeTruthy();

  // 兩個畫面都有返回鍵，最上層的是最後一個。
  await fireEvent.press(screen.getAllByRole('button', { name: '返回' }).at(-1)!);

  expect(await screen.findByText('NT$ 800')).toBeTruthy();
  expect(screen.queryByRole('button', { name: '新增服務' })).toBeNull();
});

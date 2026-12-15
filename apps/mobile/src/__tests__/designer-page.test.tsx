import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react-native';

import ContactPage from '@/app/designer/contact';
import DesignerPage from '@/app/designers/[id]';

const mockRouter = { push: jest.fn(), replace: jest.fn(), back: jest.fn(), canGoBack: jest.fn() };

jest.mock('expo-router', () => ({
  useRouter: () => mockRouter,
  useLocalSearchParams: () => ({ id: 'u1' }),
}));
jest.mock('expo-web-browser', () => ({ openBrowserAsync: jest.fn() }));
jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const profile = { userId: 'u1', displayName: 'Amber', skills: ['hair'], services: [] };
const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status });

// 走真的 hooks 和 fetcher，只換掉 fetch。
const respond = (designer: () => Response, meId = 'u1') => {
  global.fetch = jest.fn(async (url: string) => {
    if (url.endsWith('/v1/me')) return json(200, { id: meId, email: 'a@example.com', isDesigner: true });
    return /\/works(\?|$)/.test(url) ? json(200, { items: [] }) : designer();
  }) as unknown as typeof fetch;
};

const renderPage = (page = <DesignerPage />) =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { gcTime: Infinity, retryDelay: 0 }, mutations: { gcTime: Infinity } } })}>
      {page}
    </QueryClientProvider>,
  );

const originalFetch = global.fetch;
afterAll(() => {
  global.fetch = originalFetch;
});
beforeEach(() => {
  jest.clearAllMocks();
  mockRouter.canGoBack.mockReturnValue(true);
});

describe('DesignerPage', () => {
  it('says the designer is not found, without retrying', async () => {
    respond(() => json(404, { code: 'DESIGNER_NOT_FOUND', title: 'x' }));
    await renderPage();

    expect(await screen.findByText('找不到這位設計師')).toBeTruthy();
    expect(jest.mocked(global.fetch).mock.calls.filter(([url]) => String(url).endsWith('/v1/designers/u1'))).toHaveLength(1);
    await fireEvent.press(screen.getByRole('button', { name: '返回' }));
    expect(mockRouter.back).toHaveBeenCalled();
  });

  it('says so when loading fails', async () => {
    respond(() => json(500, { code: 'INTERNAL', title: 'x' }));
    await renderPage();

    expect(await screen.findByText('無法載入設計師頁，請返回後再試一次')).toBeTruthy();
  });

  it('opens the editing pages from the user’s own page', async () => {
    respond(() => json(200, profile));
    await renderPage();

    await fireEvent.press(await screen.findByRole('button', { name: '編輯' }));
    expect(mockRouter.push).toHaveBeenCalledWith('/designer/contact');
    await fireEvent.press(screen.getByRole('tab', { name: '服務價目' }));
    await fireEvent.press(screen.getByRole('button', { name: '管理服務項目' }));
    expect(mockRouter.push).toHaveBeenCalledWith('/designer/services');
  });

  it('has no editing actions on someone else’s page', async () => {
    respond(() => json(200, profile), 'u2');
    await renderPage();

    await fireEvent.press(await screen.findByRole('tab', { name: '服務價目' }));

    expect(screen.queryByRole('button', { name: '編輯' })).toBeNull();
    expect(screen.queryByRole('button', { name: '管理服務項目' })).toBeNull();
  });
});

describe('ContactPage', () => {
  it('prefills the current values and goes back after saving', async () => {
    respond(() => json(200, { ...profile, lineId: 'amber.mori' }));
    await renderPage(<ContactPage />);

    expect((await screen.findByLabelText('LINE ID')).props.value).toBe('amber.mori');
    await fireEvent.press(screen.getByRole('button', { name: '儲存' }));
    await waitFor(() => expect(mockRouter.back).toHaveBeenCalled());
  });

  it('says so when loading fails', async () => {
    respond(() => json(500, { code: 'INTERNAL', title: 'x' }));
    await renderPage(<ContactPage />);

    expect(await screen.findByText('無法載入聯繫方式，請返回後再試一次')).toBeTruthy();
    expect(screen.getByRole('button', { name: '返回' })).toBeTruthy();
  });
});

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react-native';

import ContactPage from '@/app/(app)/designer/contact';
import DesignerPage from '@/app/(app)/designers/[id]';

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

describe('DesignerPage works', () => {
  type Pending = { url: string; resolve: (body: unknown) => void };
  let pending: Pending[] = [];
  // fetcher 的逾時計時器要等請求結束才會清掉；測試結束時把沒回應的請求都回掉。
  afterEach(async () => {
    await act(async () => pending.forEach((p) => p.resolve({ items: [] })));
    pending = [];
  });
  // 每個請求都先掛著，由測試決定何時回應。
  const deferAll = () => {
    global.fetch = jest.fn(
      (url: string) =>
        new Promise<Response>((resolve) => {
          pending.push({ url, resolve: (body) => resolve(json(200, body)) });
        }),
    ) as unknown as typeof fetch;
    const answer = async (match: RegExp, body: unknown) => {
      await waitFor(() => expect(pending.some((p) => match.test(p.url))).toBe(true));
      await act(async () => pending.find((p) => match.test(p.url))!.resolve(body));
    };
    const urls = () => jest.mocked(global.fetch).mock.calls.map(([url]) => String(url));
    return { answer, urls };
  };
  const me = { id: 'u1', email: 'a@example.com', isDesigner: true };

  it('shows a spinner instead of the empty state while the works load', async () => {
    const { answer } = deferAll();
    await renderPage();
    await answer(/\/v1\/me$/, me);
    await answer(/\/v1\/designers\/u1$/, profile);

    expect(await screen.findByLabelText('載入作品')).toBeTruthy();
    expect(screen.queryByText('這裡還沒有作品')).toBeNull();
    expect(screen.queryByText('還沒有作品')).toBeNull();

    await answer(/\/v1\/me\/works$/, { items: [] });

    expect(await screen.findByText('這裡還沒有作品')).toBeTruthy();
    expect(screen.queryByLabelText('載入作品')).toBeNull();
  });

  it('does not fetch works until the current user is known', async () => {
    const { answer, urls } = deferAll();
    await renderPage();
    await answer(/\/v1\/designers\/u1$/, profile);

    expect(urls().filter((url) => url.includes('/works'))).toEqual([]);

    await answer(/\/v1\/me$/, me);

    await waitFor(() => expect(urls().filter((url) => url.includes('/works'))).toEqual([expect.stringMatching(/\/v1\/me\/works$/)]));
  });

  it('requests the next page once however many scroll events arrive while it loads', async () => {
    const { answer, urls } = deferAll();
    await renderPage();
    await answer(/\/v1\/me$/, me);
    await answer(/\/v1\/designers\/u1$/, profile);
    const work = { id: 'w1', status: 'published', description: '', tags: [], createdAt: '2026-12-14T00:00:00Z', designer: { userId: 'u1', displayName: 'Amber' } };
    await answer(/\/v1\/me\/works$/, { items: [work], nextCursor: 'c1' });
    await screen.findByTestId('work-w1');
    const content = screen.getByTestId('profile-content');
    const nearBottom = { nativeEvent: { contentOffset: { y: 1100 }, contentSize: { height: 2000 }, layoutMeasurement: { height: 800 } } };

    await fireEvent.scroll(content, nearBottom);
    await fireEvent.scroll(content, nearBottom);

    await waitFor(() => expect(urls().filter((url) => url.includes('cursor=c1'))).toHaveLength(1));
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

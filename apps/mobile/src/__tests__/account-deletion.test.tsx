import { router } from 'expo-router';
import { act, fireEvent, renderRouter, screen, waitFor } from 'expo-router/testing-library';

import { usePendingDeletion } from '@/features/auth/pendingDeletion';
import { useAuthStore } from '@/features/auth/store';

const mockStorage = new Map<string, string>();
const mockNavigate = jest.fn();

// 記下頁面自己發出的導覽；保護路由依登入狀態切換畫面不會經過 useRouter。
jest.mock('expo-router', () => {
  const actual = jest.requireActual('expo-router');
  const { useMemo } = require('react');
  return {
    ...actual,
    useRouter: () => {
      const router = actual.useRouter();
      return useMemo(() => {
        const record = (method: 'push' | 'replace') => (href: string) => {
          mockNavigate(method, href);
          router[method](href);
        };
        return { ...router, push: record('push'), replace: record('replace') };
      }, [router]);
    },
  };
});

jest.mock('expo-secure-store', () => ({
  getItemAsync: jest.fn(async (key: string) => mockStorage.get(key) ?? null),
  setItemAsync: jest.fn(async (key: string, value: string) => void mockStorage.set(key, value)),
  deleteItemAsync: jest.fn(async (key: string) => void mockStorage.delete(key)),
}));
jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const user = { id: '1', email: 'amy@example.com', nickname: 'Amy', createdAt: '2026-12-09T00:00:00Z', isDesigner: false };
const scheduledAt = '2026-12-25T03:00:00Z';
let deletionRequested = false;

// 假後端：申請刪除之後，登入會回 403，直到取消刪除。
const fetchMock = jest.fn(async (url: string) => {
  const path = new URL(url).pathname;
  switch (path) {
    case '/v1/me':
      return json(200, user);
    case '/v1/me/designer-application':
      return json(200, { application: null });
    case '/v1/me/deletion':
      deletionRequested = true;
      return json(200, { scheduledAt });
    case '/v1/auth/login':
      return deletionRequested
        ? json(403, {
            code: 'ACCOUNT_PENDING_DELETION',
            title: 'x',
            status: 403,
            deletionScheduledAt: scheduledAt,
            deletionCancelToken: 'cancel-1',
          })
        : json(200, { token: 'tok-1', user });
    case '/v1/auth/deletion/cancel':
      deletionRequested = false;
      return json(200, { token: 'tok-2', user });
    default:
      return json(404, { code: 'NOT_FOUND', title: path, status: 404 });
  }
});

const renderApp = (initialUrl = '/me') => renderRouter('./src/app', { initialUrl });

const logIn = async () => {
  await fireEvent.changeText(screen.getByLabelText('Email'), 'amy@example.com');
  await fireEvent.changeText(screen.getByLabelText('密碼'), 'correct-horse');
  await fireEvent.press(screen.getByRole('button', { name: '登入' }));
};

const openDeletePage = async () => {
  if (!screen.queryByRole('button', { name: /刪除帳號/ })) {
    await fireEvent.press(await screen.findByRole('button', { name: '設定' }));
  }
  await fireEvent.press(await screen.findByRole('button', { name: /刪除帳號/ }));
};

const deleteAccount = async () => {
  await openDeletePage();
  await fireEvent.changeText(await screen.findByLabelText('輸入密碼確認'), 'correct-horse');
  await fireEvent.press(screen.getByRole('button', { name: '刪除帳號' }));
};

const pendingTitle = '你的帳號將在\n2026 年 12 月 25 日 刪除';

describe('account deletion pages', () => {
  beforeEach(() => {
    mockStorage.clear();
    mockStorage.set('morrow.session-token', 'tok-1');
    deletionRequested = false;
    global.fetch = fetchMock as unknown as typeof fetch;
    fetchMock.mockClear();
    mockNavigate.mockClear();
    useAuthStore.setState({ status: 'loading', token: null });
    usePendingDeletion.setState({ pending: null });
  });

  it('deletes the account, keeps the deletion, then cancels it on the next sign in', async () => {
    await renderApp();

    await deleteAccount();
    await screen.findByText('歡迎回來');
    expect(screen).toHavePathname('/login');

    await logIn();
    expect(await screen.findByText(pendingTitle)).toBeTruthy();
    expect(screen).toHavePathname('/pending-deletion');

    await fireEvent.press(screen.getByRole('button', { name: '維持刪除' }));
    await screen.findByText('歡迎回來');
    expect(screen).toHavePathname('/login');
    // 回到登入頁是乾淨的表單，不保留密碼。
    expect(screen.getByLabelText('密碼').props.value).toBe('');
    expect(screen.queryByRole('alert')).toBeNull();

    await logIn();
    await fireEvent.press(await screen.findByRole('button', { name: '取消刪除並登入' }));

    // 登入後回到首頁（影片流）；切到「我的」才看得到登入狀態。
    await waitFor(() => expect(screen).toHavePathname('/'));
    await act(async () => router.navigate('/me'));
    expect(await screen.findByText('Amy')).toBeTruthy();
    expect(useAuthStore.getState().token).toBe('tok-2');
  });

  it('returns to settings from the delete page with 取消 and with the back button', async () => {
    await renderApp();

    for (const name of ['取消', '返回']) {
      await openDeletePage();
      await screen.findByLabelText('輸入密碼確認');
      expect(screen).toHavePathname('/account/delete');

      await fireEvent.press(screen.getByRole('button', { name }));
      await waitFor(() => expect(screen).toHavePathname('/settings'));
    }
  });

  it('goes to the pending page instead of showing a generic error on the login page', async () => {
    mockStorage.clear();
    deletionRequested = true;
    await renderApp('/login');
    await screen.findByText('歡迎回來');

    await logIn();

    await screen.findByText(pendingTitle);
    expect(screen.queryByText('發生錯誤，請稍後再試')).toBeNull();
    expect(mockNavigate.mock.calls).toEqual([['replace', '/pending-deletion']]);
  });

  it('shows the generic error when the pending deletion data is missing', async () => {
    mockStorage.clear();
    fetchMock.mockImplementationOnce(async () => json(403, { code: 'ACCOUNT_PENDING_DELETION', title: 'x', status: 403 }));
    await renderApp('/login');
    await screen.findByText('歡迎回來');

    await logIn();

    expect(await screen.findByText('發生錯誤，請稍後再試')).toBeTruthy();
    expect(screen).toHavePathname('/login');
    expect(mockNavigate).not.toHaveBeenCalled();
  });

  it('switches to the login page only once after deleting', async () => {
    await renderApp();
    await screen.findByText('Amy');
    await deleteAccount();
    await screen.findByText('歡迎回來');

    // 清掉 token 後保護路由會自己切到登入頁，頁面不能再跳一次。
    expect(mockNavigate.mock.calls).toEqual([
      ['push', '/settings'],
      ['push', '/account/delete'],
    ]);
  });

  it('goes straight back to login when opened without a cancel token', async () => {
    mockStorage.clear();
    await renderApp('/pending-deletion');

    expect(await screen.findByText('歡迎回來')).toBeTruthy();
    expect(screen).toHavePathname('/login');
    expect(screen.queryByText('維持刪除')).toBeNull();
  });
});

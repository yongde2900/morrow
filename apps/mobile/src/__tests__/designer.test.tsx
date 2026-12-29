import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react-native';
import type { ReactElement } from 'react';

import ApplicationScreen from '@/app/(app)/designer/application';
import ApplyScreen from '@/app/(app)/designer/apply';
import MeScreen from '@/app/(app)/(tabs)/me';

const mockRouter = { push: jest.fn(), replace: jest.fn(), back: jest.fn(), canGoBack: jest.fn() };
const mockRefetchApplication = jest.fn();
const mockRefetchMe = jest.fn();
const mockCreate = jest.fn();
let mockApplication: unknown;
let mockIsDesigner = false;
let mockLoadFailed = false;

jest.mock('expo-router/js-tabs', () => ({ useBottomTabBarHeight: () => 0 }));
jest.mock('expo-router', () => {
  const { useEffect } = require('react');
  return {
    useRouter: () => mockRouter,
    useFocusEffect: (effect: () => void) => useEffect(effect, [effect]),
  };
});
jest.mock('@/api/gen/endpoints/designer/designer', () => {
  const { useMutation } = require('@tanstack/react-query');
  return {
    getGetMyDesignerApplicationQueryKey: () => ['/v1/me/designer-application'],
    useGetMyDesignerApplication: () => ({
      data: mockApplication === undefined ? undefined : { status: 200, data: { application: mockApplication } },
      isLoading: mockApplication === undefined && !mockLoadFailed,
      refetch: mockRefetchApplication,
    }),
    useCreateDesignerApplication: (options: { mutation: object }) =>
      useMutation({ ...options.mutation, mutationFn: mockCreate }),
  };
});
jest.mock('@/api/gen/endpoints/auth/auth', () => ({
  getGetMeQueryKey: () => ['/v1/me'],
  useGetMe: () => ({
    data: { status: 200, data: { id: 'u1', email: 'amy@example.com', nickname: 'Amy', createdAt: '2026-12-09T00:00:00Z', isDesigner: mockIsDesigner } },
    isLoading: false,
    refetch: mockRefetchMe,
  }),
  useLogin: jest.fn(),
  useRegister: jest.fn(),
  useLogout: () => ({ mutate: jest.fn() }),
}));
jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const application = (status: string) => ({
  id: 'a1',
  status,
  displayName: 'Amy',
  shopName: 'Mori Hair',
  instagram: 'amy',
  skills: ['nail'],
  rejectionReason: status === 'rejected' ? 'IG 找不到作品' : undefined,
  createdAt: '2026-12-11T00:00:00Z',
});

const renderPage = (page: ReactElement) =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false, gcTime: 0 } } })}>
      {page}
    </QueryClientProvider>,
  );

const fill = async () => {
  await fireEvent.changeText(screen.getByLabelText('姓名或稱呼'), 'Amy');
  await fireEvent.changeText(screen.getByLabelText('任職店家'), 'Mori Hair');
  await fireEvent.changeText(screen.getByLabelText('Instagram 帳號'), 'amy');
  await fireEvent.press(screen.getByRole('button', { name: '美甲' }));
  await fireEvent.press(screen.getByRole('button', { name: '送出申請' }));
};

beforeEach(() => {
  jest.clearAllMocks();
  mockRouter.canGoBack.mockReturnValue(true);
  mockApplication = null;
  mockIsDesigner = false;
  mockLoadFailed = false;
});

describe('ApplyScreen', () => {
  it('shows an empty form when there is no application', async () => {
    await renderPage(<ApplyScreen />);

    expect(screen.getByLabelText('姓名或稱呼').props.value).toBe('');
    expect(mockRouter.replace).not.toHaveBeenCalled();
  });

  it('waits for the application, then prefills the rejected one', async () => {
    mockApplication = undefined;
    const client = new QueryClient();
    const page = () => (
      <QueryClientProvider client={client}>
        <ApplyScreen />
      </QueryClientProvider>
    );
    const view = await render(page());
    expect(screen.queryByLabelText('姓名或稱呼')).toBeNull();

    mockApplication = application('rejected');
    await view.rerender(page());

    expect(screen.getByLabelText('姓名或稱呼').props.value).toBe('Amy');
    expect(screen.getByLabelText('任職店家').props.value).toBe('Mori Hair');
    expect(screen.getByRole('button', { name: '美甲' }).props.accessibilityState.selected).toBe(true);
  });

  it('replaces itself with the status page after submitting', async () => {
    mockCreate.mockResolvedValue({ status: 201, data: application('pending') });
    await renderPage(<ApplyScreen />);

    await fill();

    await waitFor(() => expect(mockRouter.replace).toHaveBeenCalledWith('/designer/application'));
    expect(mockRouter.replace).toHaveBeenCalledTimes(1);
    expect(mockCreate.mock.calls[0][0]).toEqual({
      data: { displayName: 'Amy', shopName: 'Mori Hair', instagram: 'amy', skills: ['nail'] },
    });
  });

  it('shows the message for a failed submit', async () => {
    const { ApiError } = require('@/api/fetcher');
    mockCreate.mockRejectedValue(new ApiError(409, 'APPLICATION_PENDING', 'x'));
    await renderPage(<ApplyScreen />);

    await fill();

    expect(await screen.findByText('你已經有一筆申請在審核中')).toBeTruthy();
    expect(mockRouter.replace).not.toHaveBeenCalled();
  });

  it.each(['pending', 'approved'])('redirects when the application is %s', async (status) => {
    mockApplication = application(status);
    await renderPage(<ApplyScreen />);

    expect(mockRouter.replace).toHaveBeenCalledWith('/designer/application');
    expect(screen.queryByLabelText('姓名或稱呼')).toBeNull();
  });

  it('goes back, or home when there is no previous screen', async () => {
    await renderPage(<ApplyScreen />);

    await fireEvent.press(screen.getByRole('button', { name: '返回' }));
    expect(mockRouter.back).toHaveBeenCalled();

    mockRouter.canGoBack.mockReturnValue(false);
    await fireEvent.press(screen.getByRole('button', { name: '返回' }));
    expect(mockRouter.replace).toHaveBeenCalledWith('/');
  });

  it('keeps the back button and says so when loading fails', async () => {
    mockApplication = undefined;
    mockLoadFailed = true;
    await renderPage(<ApplyScreen />);

    expect(screen.getByRole('button', { name: '返回' })).toBeTruthy();
    expect(screen.getByText('無法載入申請資料，請返回後再試一次')).toBeTruthy();
  });
});

describe('ApplicationScreen', () => {
  it('shows the status and refetches the application and the user once on focus', async () => {
    mockApplication = application('pending');
    const client = new QueryClient();
    const page = () => (
      <QueryClientProvider client={client}>
        <ApplicationScreen />
      </QueryClientProvider>
    );
    const view = await render(page());
    await view.rerender(page());

    expect(screen.getByText('審核中')).toBeTruthy();
    expect(screen.getByRole('button', { name: '返回' })).toBeTruthy();
    expect(mockRefetchApplication).toHaveBeenCalledTimes(1);
    expect(mockRefetchMe).toHaveBeenCalledTimes(1);
  });

  it('opens the form again from a rejected application', async () => {
    mockApplication = application('rejected');
    await renderPage(<ApplicationScreen />);

    await fireEvent.press(screen.getByRole('button', { name: '重新申請' }));

    expect(mockRouter.replace).toHaveBeenCalledWith('/designer/apply');
    expect(mockRouter.push).not.toHaveBeenCalled();
  });

  it('goes to the form when the user never applied', async () => {
    await renderPage(<ApplicationScreen />);

    expect(mockRouter.replace).toHaveBeenCalledWith('/designer/apply');
  });

  it('keeps the back button and says so when loading fails', async () => {
    mockApplication = undefined;
    mockLoadFailed = true;
    await renderPage(<ApplicationScreen />);

    expect(screen.getByRole('button', { name: '返回' })).toBeTruthy();
    expect(screen.getByText('無法載入申請資料，請返回後再試一次')).toBeTruthy();
  });
});

describe('MeScreen designer entry', () => {
  it.each([
    [null, '申請成為設計師', '/designer/apply'],
    [application('pending'), '申請狀態', '/designer/application'],
    [application('rejected'), '申請狀態', '/designer/application'],
  ])('opens the right page (%#)', async (current, label, href) => {
    mockApplication = current;
    await renderPage(<MeScreen />);

    await fireEvent.press(screen.getByText(label));

    expect(mockRouter.push).toHaveBeenCalledWith(href);
    expect(mockRefetchApplication).toHaveBeenCalledTimes(1);
  });

  it('opens a designer’s own page', async () => {
    mockIsDesigner = true;
    await renderPage(<MeScreen />);

    await fireEvent.press(screen.getByRole('button', { name: /我的設計師頁/ }));

    expect(mockRouter.push).toHaveBeenCalledWith('/designers/u1');
  });
});

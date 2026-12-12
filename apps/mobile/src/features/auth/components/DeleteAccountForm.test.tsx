jest.mock('expo-secure-store', () => ({
  getItemAsync: jest.fn(async () => null),
  setItemAsync: jest.fn(async () => undefined),
  deleteItemAsync: jest.fn(async () => undefined),
}));
jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react-native';
import { StyleSheet, Text } from 'react-native';

import { colors } from '@/ui/theme';

import { useAuthStore } from '../store';
import { DeleteAccountForm } from './DeleteAccountForm';

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const fetchMock = jest.fn();
const onDeleted = jest.fn();
const onCancel = jest.fn();

const renderForm = () =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false, gcTime: 0 } } })}>
      <DeleteAccountForm header={<Text>返回鍵</Text>} onDeleted={onDeleted} onCancel={onCancel} />
    </QueryClientProvider>,
  );

const submit = async (password: string) => {
  await fireEvent.changeText(screen.getByLabelText('輸入密碼確認'), password);
  await fireEvent.press(screen.getByRole('button', { name: '刪除帳號' }));
};

describe('DeleteAccountForm', () => {
  beforeEach(() => {
    jest.clearAllMocks();
    fetchMock.mockReset();
    global.fetch = fetchMock;
    useAuthStore.setState({ status: 'signedIn', token: 'tok-1' });
  });

  it('shows the header, the explanation and everything that will be deleted', async () => {
    await renderForm();

    for (const text of [
      '返回鍵',
      '送出後會立刻登出所有裝置。帳號會保留 14 天，這段期間重新登入就能取消刪除。',
      '14 天後會永久刪除，無法復原',
      '帳號和登入資料',
      '個人資料和風格偏好',
      '設計師資料和身分審核紀錄',
      '作品集：上傳的影片和照片',
      '你發表的留言',
      '按讚、收藏和追蹤的紀錄',
      '刪除完成前，這個 email 不能用來註冊新帳號。',
      '輸入密碼確認',
      '取消',
    ]) {
      expect(screen.getByText(text)).toBeTruthy();
    }
    expect(screen.getAllByText('刪除帳號')).toHaveLength(2); // 標題和按鈕
  });

  it('does not send an empty password', async () => {
    await renderForm();

    await fireEvent.press(screen.getByRole('button', { name: '刪除帳號' }));
    await fireEvent(screen.getByLabelText('輸入密碼確認'), 'submitEditing');

    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('sends the password, signs out and calls onDeleted', async () => {
    fetchMock.mockResolvedValue(json(200, { scheduledAt: '2026-12-25T03:00:00Z' }));
    await renderForm();

    await submit('correct-horse');

    await waitFor(() => expect(onDeleted).toHaveBeenCalledTimes(1));
    expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({ password: 'correct-horse' });
    expect(useAuthStore.getState()).toMatchObject({ status: 'signedOut', token: null });
  });

  it('shows the wrong password message and stays', async () => {
    fetchMock.mockResolvedValue(json(422, { code: 'INVALID_PASSWORD', title: 'x', status: 422 }));
    await renderForm();

    await submit('wrong');

    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('密碼不正確'));
    expect(onDeleted).not.toHaveBeenCalled();
  });

  it('shows the login lockout message after too many attempts', async () => {
    fetchMock.mockResolvedValue(json(429, { code: 'TOO_MANY_ATTEMPTS', title: 'x', status: 429 }));
    await renderForm();

    await submit('wrong');

    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('登入失敗太多次，請 15 分鐘後再試'));
  });

  it('clears the error and the red border once the password is edited', async () => {
    fetchMock.mockResolvedValue(json(422, { code: 'INVALID_PASSWORD', title: 'x', status: 422 }));
    await renderForm();
    const borderColor = () => StyleSheet.flatten(screen.getByLabelText('輸入密碼確認').props.style).borderColor;

    await submit('wrong');
    await waitFor(() => expect(screen.getByRole('alert')).toBeTruthy());
    expect(borderColor()).toBe(colors.error);

    await fireEvent.changeText(screen.getByLabelText('輸入密碼確認'), 'wrong2');

    await waitFor(() => expect(screen.queryByRole('alert')).toBeNull());
    expect(borderColor()).toBe(colors.border);
  });

  it('calls onCancel', async () => {
    await renderForm();

    await fireEvent.press(screen.getByRole('button', { name: '取消' }));

    expect(onCancel).toHaveBeenCalledTimes(1);
  });
});

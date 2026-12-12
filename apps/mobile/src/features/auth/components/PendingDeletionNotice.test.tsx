jest.mock('expo-secure-store', () => ({
  getItemAsync: jest.fn(async () => null),
  setItemAsync: jest.fn(async () => undefined),
  deleteItemAsync: jest.fn(async () => undefined),
}));
jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react-native';
import { Alert } from 'react-native';

import { usePendingDeletion } from '../pendingDeletion';
import { useAuthStore } from '../store';
import { PendingDeletionNotice } from './PendingDeletionNotice';

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const fetchMock = jest.fn();
const onCancelled = jest.fn();
const onKeep = jest.fn();
const scheduledAt = '2026-12-25T03:00:00Z';

const renderNotice = () =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false, gcTime: 0 } } })}>
      <PendingDeletionNotice scheduledAt={scheduledAt} onCancelled={onCancelled} onKeep={onKeep} />
    </QueryClientProvider>,
  );

describe('PendingDeletionNotice', () => {
  beforeEach(() => {
    jest.clearAllMocks();
    fetchMock.mockReset();
    global.fetch = fetchMock;
    useAuthStore.setState({ status: 'signedOut', token: null });
    usePendingDeletion.setState({ pending: { scheduledAt, cancelToken: 'cancel-1' } });
  });

  it('fills in the deletion and request dates', async () => {
    await renderNotice();

    expect(screen.getByText('你的帳號將在 2026 年 12 月 25 日 刪除')).toBeTruthy();
    expect(screen.getByText('你在 2026 年 12 月 11 日 申請刪除帳號。取消刪除後，帳號會恢復正常，可以繼續使用。')).toBeTruthy();
    expect(screen.getByText('選擇維持刪除，帳號會在 2026 年 12 月 25 日 永久刪除，無法復原。')).toBeTruthy();
  });

  it('cancels the deletion with the cancel token and calls onCancelled', async () => {
    fetchMock.mockResolvedValue(
      json(200, { token: 'tok-2', user: { id: '1', email: 'amy@example.com', createdAt: '2026-12-09T00:00:00Z', isDesigner: false } }),
    );
    await renderNotice();

    await fireEvent.press(screen.getByRole('button', { name: '取消刪除並登入' }));

    await waitFor(() => expect(onCancelled).toHaveBeenCalledTimes(1));
    expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({ cancelToken: 'cancel-1' });
    expect(useAuthStore.getState()).toMatchObject({ status: 'signedIn', token: 'tok-2' });
    expect(onKeep).not.toHaveBeenCalled();
  });

  it('asks to sign in again on an invalid cancel token, then calls onKeep', async () => {
    const alert = jest.spyOn(Alert, 'alert').mockImplementation(() => {});
    fetchMock.mockResolvedValue(json(401, { code: 'INVALID_CANCEL_TOKEN', title: 'x', status: 401 }));
    await renderNotice();

    await fireEvent.press(screen.getByRole('button', { name: '取消刪除並登入' }));

    await waitFor(() => expect(alert).toHaveBeenCalledWith('請重新登入', undefined, expect.any(Array)));
    expect(onKeep).not.toHaveBeenCalled(); // 使用者看到訊息、按下確認後才離開
    await act(async () => alert.mock.calls[0][2]?.[0].onPress?.());
    expect(onKeep).toHaveBeenCalledTimes(1);
    expect(usePendingDeletion.getState().pending).toBeNull();
    expect(onCancelled).not.toHaveBeenCalled();
    alert.mockRestore();
  });

  it('shows other errors in place', async () => {
    fetchMock.mockRejectedValue(new TypeError('Network request failed'));
    await renderNotice();

    await fireEvent.press(screen.getByRole('button', { name: '取消刪除並登入' }));

    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('無法連線，請檢查網路'));
    expect(onKeep).not.toHaveBeenCalled();
    expect(usePendingDeletion.getState().pending).not.toBeNull();
  });

  it('keeps the deletion: calls onKeep and forgets the cancel token', async () => {
    await renderNotice();

    await fireEvent.press(screen.getByRole('button', { name: '維持刪除' }));

    expect(onKeep).toHaveBeenCalledTimes(1);
    expect(usePendingDeletion.getState().pending).toBeNull();
    expect(fetchMock).not.toHaveBeenCalled();
  });
});

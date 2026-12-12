jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, render, screen } from '@testing-library/react-native';
import { AccessibilityInfo, Keyboard } from 'react-native';

import { useServiceStatus } from '../store';
import { ServiceUnavailableOverlay } from './ServiceUnavailableOverlay';

const title = '暫時無法連線到 Morrow';

const renderOverlay = () =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ServiceUnavailableOverlay />
    </QueryClientProvider>,
  );

const markUnavailable = () => act(async () => useServiceStatus.getState().markUnavailable());

describe('ServiceUnavailableOverlay', () => {
  beforeEach(() => {
    useServiceStatus.setState({ status: 'available' });
    // 重新連線的檢查一直沒有回應，畫面停在 M8；卸載時取消檢查。
    global.fetch = jest.fn(
      (_url: unknown, init?: RequestInit) =>
        new Promise<Response>((_resolve, reject) => {
          init?.signal?.addEventListener('abort', () => reject(new Error('Aborted')));
        }),
    );
  });

  afterEach(() => {
    jest.restoreAllMocks();
  });

  it('renders nothing while available', async () => {
    await renderOverlay();
    expect(screen.toJSON()).toBeNull();
  });

  it('shows M8 without any button and dismisses the keyboard', async () => {
    const dismiss = jest.spyOn(Keyboard, 'dismiss').mockImplementation(() => {});
    const view = await renderOverlay();

    await markUnavailable();

    expect(screen.getByText(title)).toBeTruthy();
    expect(screen.getByText('請確認網路連線，或稍後再試。連線恢復後，會自動回到剛才的畫面。')).toBeTruthy();
    expect(screen.getByText('正在重新連線…')).toBeTruthy();
    expect(screen.queryByRole('button')).toBeNull();
    expect(dismiss).toHaveBeenCalled();
    await view.unmount();
  });

  it('marks the title as a header and announces it', async () => {
    const announce = jest.spyOn(AccessibilityInfo, 'announceForAccessibility').mockImplementation(() => {});
    // preset 的 mock 會留著前面測試的呼叫紀錄。
    announce.mockClear();
    const view = await renderOverlay();

    await markUnavailable();

    expect(screen.getByRole('header', { name: title })).toBeTruthy();
    expect(announce).toHaveBeenCalledTimes(1);
    expect(announce).toHaveBeenCalledWith(title);
    await view.unmount();
  });

  it('shows a single M8 when marked twice', async () => {
    const view = await renderOverlay();

    await markUnavailable();
    await markUnavailable();

    expect(screen.getAllByText(title)).toHaveLength(1);
    await view.unmount();
  });
});

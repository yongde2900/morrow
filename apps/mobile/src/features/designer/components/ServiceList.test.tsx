import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react-native';
import { GestureHandlerRootView, State } from 'react-native-gesture-handler';
import { fireGestureHandler, getByGestureTestId } from 'react-native-gesture-handler/jest-utils';

import type { DesignerService } from '@/api/gen/models';

import { ServiceList } from './ServiceList';

jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status });

const services: DesignerService[] = [
  { id: 's1', name: '剪髮', durationMinutes: 60, price: 800, priceIsStarting: false },
  { id: 's2', name: '染髮', durationMinutes: 150, price: 3200, priceIsStarting: true },
  { id: 's3', name: '護髮', price: 1500, priceIsStarting: true },
];

// 走真的 hooks 和 fetcher，只換掉 fetch。
let respond: () => Promise<Response>;
const originalFetch = global.fetch;
beforeEach(() => {
  respond = async () => json(200, { services });
  global.fetch = jest.fn(() => respond()) as unknown as typeof fetch;
});
afterAll(() => {
  global.fetch = originalFetch;
});

const renderList = async (items: DesignerService[] = services) => {
  const client = new QueryClient({ defaultOptions: { mutations: { retry: false, gcTime: 0 } } });
  const tree = (shown: DesignerService[]) => (
    <QueryClientProvider client={client}>
      <GestureHandlerRootView>
        <ServiceList services={shown} />
      </GestureHandlerRootView>
    </QueryClientProvider>
  );
  const { rerender } = await render(tree(items));
  return { update: (next: DesignerService[]) => rerender(tree(next)) };
};

const names = () => screen.getAllByTestId('service-name').map((node) => node.props.children);
const card = (name: string) => screen.getByRole('button', { name: new RegExp(`^${name}`) });
const accessibilityAction = (name: string, actionName: string) =>
  fireEvent(card(name), 'accessibilityAction', { nativeEvent: { actionName } });
const sentOrder = () => {
  const [url, init] = jest.mocked(global.fetch).mock.calls[0];
  expect(new URL(String(url)).pathname).toBe('/v1/me/designer/services/order');
  expect(init?.method).toBe('PUT');
  return JSON.parse(init?.body as string).serviceIds;
};

describe('ServiceList', () => {
  it('shows a card with the price line for each service', async () => {
    await renderList();

    expect(screen.getByText('服務項目')).toBeTruthy();
    expect(screen.getByText('按住右側拖曳排序')).toBeTruthy();
    expect(names()).toEqual(['剪髮', '染髮', '護髮']);
    expect(screen.getByText('約 60 分鐘 · NT$ 800')).toBeTruthy();
    expect(screen.getByText('約 150 分鐘 · NT$ 3,200 起')).toBeTruthy();
    expect(screen.getByText('NT$ 1,500 起')).toBeTruthy();
    expect(card('剪髮').props.accessibilityActions).toEqual([
      { name: 'moveUp', label: '上移' },
      { name: 'moveDown', label: '下移' },
    ]);
  });

  it('offers the move actions once per card, not again on the drag handle', async () => {
    await renderList();

    // 三張卡片和「新增服務」。
    expect(screen.getAllByRole('button')).toHaveLength(4);
    expect(screen.queryByLabelText(/拖曳排序：/)).toBeNull();
  });

  it('opens a blank panel to add and a filled one to edit', async () => {
    await renderList();

    await fireEvent.press(screen.getByRole('button', { name: '新增服務' }));
    expect(screen.getByLabelText('服務名稱').props.value).toBe('');
    await fireEvent.press(screen.getByRole('button', { name: '關閉' }));
    expect(screen.queryByLabelText('服務名稱')).toBeNull();

    await fireEvent.press(card('染髮'));
    expect(screen.getByLabelText('服務名稱').props.value).toBe('染髮');
  });

  it('stops at 30 services', async () => {
    await renderList(Array.from({ length: 30 }, (_, i) => ({ id: `s${i}`, name: `項目 ${i}`, price: 1, priceIsStarting: false })));

    const add = screen.getByRole('button', { name: '新增服務' });
    expect(add.props.accessibilityState.disabled).toBe(true);
    expect(screen.getByText('最多 30 個服務項目')).toBeTruthy();
  });

  it('moves a service down with the accessibility action', async () => {
    let finish: (res: Response) => void = () => {};
    respond = () => new Promise<Response>((resolve) => (finish = resolve));
    await renderList();

    await accessibilityAction('剪髮', 'moveDown');

    expect(names()).toEqual(['染髮', '剪髮', '護髮']);
    await waitFor(() => expect(global.fetch).toHaveBeenCalled());
    expect(sentOrder()).toEqual(['s2', 's1', 's3']);

    // 上一次排序還沒回來時不送下一次。
    await accessibilityAction('護髮', 'moveUp');
    expect(global.fetch).toHaveBeenCalledTimes(1);
    await act(async () => finish(json(200, { services })));
  });

  it('shows a service added while a new order is being saved', async () => {
    let finish: (res: Response) => void = () => {};
    respond = () => new Promise<Response>((resolve) => (finish = resolve));
    const { update } = await renderList();
    await accessibilityAction('剪髮', 'moveDown');

    await update([...services, { id: 's4', name: '燙髮', price: 2500, priceIsStarting: false }]);

    expect(names()).toEqual(['染髮', '剪髮', '護髮', '燙髮']);
    await act(async () => finish(json(200, { services })));
  });

  it('does nothing when the first service is moved up', async () => {
    await renderList();

    await accessibilityAction('剪髮', 'moveUp');

    expect(global.fetch).not.toHaveBeenCalled();
  });

  it('sends the new order after dragging a card by its handle', async () => {
    await renderList();

    await act(async () => {
      fireGestureHandler(getByGestureTestId('drag-s1'), [
        { state: State.BEGAN },
        { state: State.ACTIVE, translationY: 0 },
        { state: State.ACTIVE, translationY: 170 },
        { state: State.END, translationY: 170 },
      ]);
    });

    await waitFor(() => expect(global.fetch).toHaveBeenCalled());
    expect(sentOrder()).toEqual(['s2', 's3', 's1']);
  });

  it('restores the order and says so when saving it fails', async () => {
    respond = async () => json(500, { code: 'INTERNAL', title: 'x' });
    await renderList();

    await accessibilityAction('護髮', 'moveUp');

    expect(await screen.findByRole('alert')).toHaveTextContent('發生錯誤，請稍後再試');
    expect(names()).toEqual(['剪髮', '染髮', '護髮']);
  });
});

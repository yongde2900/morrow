import { act, fireEvent, render, screen } from '@testing-library/react-native';
import { Keyboard, ScrollView, StyleSheet, Text, TextInput, type EmitterSubscription, type KeyboardEventName } from 'react-native';

import { ApplicationForm } from './ApplicationForm';

jest.mock('react-native-safe-area-context', () => ({
  ...require('react-native-safe-area-context/jest/mock').default,
  useSafeAreaInsets: () => ({ top: 62, bottom: 34, left: 0, right: 0 }),
}));

// 攔下 Keyboard.addListener，讓測試自己發送鍵盤事件。
function mockKeyboard() {
  const listeners = new Map<KeyboardEventName, () => void>();
  const spy = jest.spyOn(Keyboard, 'addListener').mockImplementation((name, listener) => {
    listeners.set(name, listener as () => void);
    return { remove: () => listeners.delete(name) } as unknown as EmitterSubscription;
  });
  return {
    listeners,
    emit: (name: KeyboardEventName) => act(() => listeners.get(name)?.()),
    restore: () => spy.mockRestore(),
  };
}

const initial = { displayName: 'Amy', shopName: 'Mori Hair', instagram: 'amy', skills: ['nail' as const] };
const chip = (name: string) => screen.getByRole('button', { name });
const submit = () => fireEvent.press(screen.getByRole('button', { name: '送出申請' }));

describe('ApplicationForm', () => {
  it('shows the title and the copy', async () => {
    await render(<ApplicationForm pending={false} onSubmit={jest.fn()} />);

    expect(screen.getByText('申請成為設計師')).toBeTruthy();
    expect(screen.getByText('審核通過後就能上傳作品。我們會在 3 個工作天內回覆。')).toBeTruthy();
    expect(screen.getByText('送出後，我們會透過你填的 Instagram 或店家確認身分。聯繫方式可以在審核通過後於個人頁設定。')).toBeTruthy();
    expect(screen.getByPlaceholderText('店名與分店')).toBeTruthy();
    expect(screen.getByPlaceholderText('@')).toBeTruthy();
  });

  it('renders the header', async () => {
    await render(<ApplicationForm header={<Text>返回</Text>} pending={false} onSubmit={jest.fn()} />);
    expect(screen.getByText('返回')).toBeTruthy();
  });

  it('toggles skill chips', async () => {
    await render(<ApplicationForm pending={false} onSubmit={jest.fn()} />);

    await fireEvent.press(chip('美髮'));
    await fireEvent.press(chip('彩妝'));
    expect(chip('美髮').props.accessibilityState.selected).toBe(true);
    expect(chip('彩妝').props.accessibilityState.selected).toBe(true);
    expect(chip('美甲').props.accessibilityState.selected).toBe(false);

    await fireEvent.press(chip('美髮'));
    expect(chip('美髮').props.accessibilityState.selected).toBe(false);
  });

  it('shows field errors and does not submit when fields are empty', async () => {
    const onSubmit = jest.fn();
    await render(<ApplicationForm pending={false} onSubmit={onSubmit} />);

    await submit();

    expect(screen.getByText('請填寫 1 到 30 個字的姓名或稱呼')).toBeTruthy();
    expect(screen.getByText('請填寫 1 到 50 個字的店名')).toBeTruthy();
    expect(screen.getByText('Instagram 帳號只能有英文、數字、底線和句點，最多 30 個字')).toBeTruthy();
    expect(screen.getByText('請至少選一個擅長項目')).toBeTruthy();
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it('submits the raw values with skills in option order', async () => {
    const onSubmit = jest.fn();
    await render(<ApplicationForm pending={false} onSubmit={onSubmit} />);

    await fireEvent.changeText(screen.getByLabelText('姓名或稱呼'), ' Amy ');
    await fireEvent.changeText(screen.getByLabelText('任職店家'), 'Mori Hair');
    await fireEvent.changeText(screen.getByLabelText('Instagram 帳號'), '@Amy.Hair');
    await fireEvent.press(chip('彩妝'));
    await fireEvent.press(chip('美髮'));
    await submit();

    expect(onSubmit).toHaveBeenCalledWith({ displayName: ' Amy ', shopName: 'Mori Hair', instagram: '@Amy.Hair', skills: ['hair', 'makeup'] });
  });

  it('prefills from initial', async () => {
    await render(<ApplicationForm initial={initial} pending={false} onSubmit={jest.fn()} />);

    expect(screen.getByLabelText('姓名或稱呼').props.value).toBe('Amy');
    expect(screen.getByLabelText('任職店家').props.value).toBe('Mori Hair');
    expect(screen.getByLabelText('Instagram 帳號').props.value).toBe('amy');
    expect(chip('美甲').props.accessibilityState.selected).toBe(true);
  });

  it('shows the server error as an alert above the submit button', async () => {
    await render(<ApplicationForm pending={false} error="你已經有一筆申請在審核中" onSubmit={jest.fn()} />);

    expect(screen.getByRole('alert')).toHaveTextContent('你已經有一筆申請在審核中');
    expect(screen.getByTestId('application-form-bottom')).toHaveTextContent(/你已經有一筆申請在審核中.*送出申請/);
  });

  it('does not submit while pending', async () => {
    const onSubmit = jest.fn();
    await render(<ApplicationForm initial={initial} pending onSubmit={onSubmit} />);

    await submit();
    await fireEvent(screen.getByLabelText('Instagram 帳號'), 'submitEditing');

    expect(onSubmit).not.toHaveBeenCalled();
  });

  it('moves focus to the next field, and submits from the last one', async () => {
    const focus = jest.spyOn(TextInput.prototype, 'focus');
    const onSubmit = jest.fn();
    await render(<ApplicationForm initial={initial} pending={false} onSubmit={onSubmit} />);
    const focused = () => focus.mock.contexts.map((c) => (c as unknown as { props: { accessibilityLabel: string } }).props.accessibilityLabel);

    await fireEvent(screen.getByLabelText('姓名或稱呼'), 'submitEditing');
    await fireEvent(screen.getByLabelText('任職店家'), 'submitEditing');
    expect(focused()).toEqual(['任職店家', 'Instagram 帳號']);
    expect(onSubmit).not.toHaveBeenCalled();

    await fireEvent(screen.getByLabelText('Instagram 帳號'), 'submitEditing');
    expect(onSubmit).toHaveBeenCalledWith(initial);
    focus.mockRestore();
  });

  it('dismisses the keyboard when tapping outside the fields', async () => {
    const dismiss = jest.spyOn(Keyboard, 'dismiss');
    await render(<ApplicationForm pending={false} onSubmit={jest.fn()} />);

    await fireEvent.press(screen.getByTestId('application-form-background'));

    expect(dismiss).toHaveBeenCalled();
    dismiss.mockRestore();
  });

  it('scrolls to the end while the keyboard is shown and drops the bottom inset', async () => {
    const keyboard = mockKeyboard();
    const scrollToEnd = jest.spyOn(ScrollView.prototype, 'scrollToEnd');
    const paddingBottom = () => StyleSheet.flatten(screen.getByTestId('application-form-bottom').props.style).paddingBottom;
    const { unmount } = await render(<ApplicationForm pending={false} onSubmit={jest.fn()} />);
    expect(paddingBottom()).toBe(66);

    await keyboard.emit('keyboardWillShow');
    expect(paddingBottom()).toBe(32);
    await keyboard.emit('keyboardDidShow');
    expect(scrollToEnd).toHaveBeenLastCalledWith({ animated: true });
    await fireEvent(screen.getByTestId('application-form-scroll'), 'contentSizeChange', 390, 500);
    expect(scrollToEnd).toHaveBeenLastCalledWith({ animated: false });

    await keyboard.emit('keyboardWillHide');
    scrollToEnd.mockClear();
    await fireEvent(screen.getByTestId('application-form-scroll'), 'contentSizeChange', 390, 520);
    expect(scrollToEnd).not.toHaveBeenCalled();
    expect(paddingBottom()).toBe(66);

    await unmount();
    expect(keyboard.listeners.size).toBe(0);
    scrollToEnd.mockRestore();
    keyboard.restore();
  });
});

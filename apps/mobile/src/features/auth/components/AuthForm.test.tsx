import { act, fireEvent, render, screen } from '@testing-library/react-native';
import { Keyboard, ScrollView, StyleSheet, Text, TextInput, type EmitterSubscription, type KeyboardEventName } from 'react-native';

import { AuthForm } from './AuthForm';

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

const form = <AuthForm title="登入" subtitle="副標" submitLabel="登入" pending={false} onSubmit={jest.fn()} />;
const paddingOf = (testID: string, prop = 'style') => StyleSheet.flatten(screen.getByTestId(testID).props[prop]);

describe('AuthForm', () => {
  it('submits the trimmed email and the password', async () => {
    const onSubmit = jest.fn();
    await render(<AuthForm title="登入" subtitle="副標" submitLabel="登入" pending={false} onSubmit={onSubmit} />);

    await fireEvent.changeText(screen.getByLabelText('Email'), '  amy@example.com ');
    await fireEvent.changeText(screen.getByLabelText('密碼'), 'correct-horse');
    await fireEvent.press(screen.getByRole('button', { name: '登入' }));

    expect(onSubmit).toHaveBeenCalledWith('amy@example.com', 'correct-horse');
  });

  it('submits from the keyboard with the trimmed email and the password', async () => {
    const onSubmit = jest.fn();
    await render(<AuthForm title="登入" subtitle="副標" submitLabel="登入" pending={false} onSubmit={onSubmit} />);

    await fireEvent.changeText(screen.getByLabelText('Email'), '  amy@example.com ');
    await fireEvent.changeText(screen.getByLabelText('密碼'), 'correct-horse');
    await fireEvent(screen.getByLabelText('密碼'), 'submitEditing');

    expect(onSubmit).toHaveBeenCalledWith('amy@example.com', 'correct-horse');
  });

  it('does not submit from the keyboard while pending', async () => {
    const onSubmit = jest.fn();
    await render(<AuthForm title="登入" subtitle="副標" submitLabel="登入" pending onSubmit={onSubmit} />);

    await fireEvent(screen.getByLabelText('密碼'), 'submitEditing');

    expect(onSubmit).not.toHaveBeenCalled();
  });

  it('shows the error message', async () => {
    await render(<AuthForm title="登入" subtitle="副標" submitLabel="登入" pending={false} error="Email 或密碼不正確" onSubmit={jest.fn()} />);
    expect(screen.getByText('Email 或密碼不正確')).toBeTruthy();
  });

  it('disables submit while pending', async () => {
    const onSubmit = jest.fn();
    await render(<AuthForm title="登入" subtitle="副標" submitLabel="登入" pending onSubmit={onSubmit} />);
    await fireEvent.press(screen.getByRole('button', { name: '登入' }));
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it('renders the footer', async () => {
    await render(<AuthForm title="登入" subtitle="副標" submitLabel="登入" pending={false} onSubmit={jest.fn()} footer={<Text>還沒有帳號？</Text>} />);
    expect(screen.getByText('還沒有帳號？')).toBeTruthy();
  });

  it('shows the field labels', async () => {
    await render(<AuthForm title="登入" subtitle="副標" submitLabel="送出" pending={false} onSubmit={jest.fn()} />);
    expect(screen.getByText('Email')).toBeTruthy();
    expect(screen.getByText('密碼')).toBeTruthy();
  });

  it('shows the subtitle and the password hint', async () => {
    await render(
      <AuthForm title="建立帳號" subtitle="副標" passwordHint="8 到 128 個字元" submitLabel="註冊" pending={false} onSubmit={jest.fn()} />,
    );
    expect(screen.getByText('副標')).toBeTruthy();
    expect(screen.getByText('8 到 128 個字元')).toBeTruthy();
  });

  it('marks the error as an alert', async () => {
    await render(<AuthForm title="登入" subtitle="副標" submitLabel="登入" pending={false} error="Email 或密碼不正確" onSubmit={jest.fn()} />);
    expect(screen.getByRole('alert')).toHaveTextContent('Email 或密碼不正確');
  });

  it('moves focus to the password field when pressing next on the email field', async () => {
    const focus = jest.spyOn(TextInput.prototype, 'focus');
    const onSubmit = jest.fn();
    await render(<AuthForm title="登入" subtitle="副標" submitLabel="登入" pending={false} onSubmit={onSubmit} />);

    await fireEvent(screen.getByLabelText('Email'), 'submitEditing');

    expect(focus).toHaveBeenCalledTimes(1);
    expect((focus.mock.contexts[0] as unknown as { props: { accessibilityLabel: string } }).props.accessibilityLabel).toBe('密碼');
    expect(onSubmit).not.toHaveBeenCalled();
    focus.mockRestore();
  });

  it('asks for a nickname when registering', async () => {
    const onSubmit = jest.fn();
    await render(<AuthForm withNickname title="建立帳號" subtitle="副標" submitLabel="註冊" pending={false} onSubmit={onSubmit} />);

    await fireEvent.changeText(screen.getByLabelText('Email'), 'amy@example.com');
    await fireEvent.changeText(screen.getByLabelText('密碼'), 'correct-horse');
    await fireEvent.press(screen.getByRole('button', { name: '註冊' }));

    expect(onSubmit).not.toHaveBeenCalled();
    expect(screen.getByRole('alert')).toHaveTextContent('暱稱需要 1 到 30 個字');

    await fireEvent.changeText(screen.getByLabelText('暱稱'), ' 小美 ');
    await fireEvent.press(screen.getByRole('button', { name: '註冊' }));

    expect(onSubmit).toHaveBeenCalledWith('amy@example.com', 'correct-horse', '小美');
  });

  it('has no nickname field when signing in', async () => {
    await render(form);

    expect(screen.queryByLabelText('暱稱')).toBeNull();
  });

  it('dismisses the keyboard when tapping outside the fields', async () => {
    const dismiss = jest.spyOn(Keyboard, 'dismiss');
    await render(<AuthForm title="登入" subtitle="副標" submitLabel="登入" pending={false} onSubmit={jest.fn()} />);

    await fireEvent.press(screen.getByTestId('auth-form-background'));

    expect(dismiss).toHaveBeenCalled();
    dismiss.mockRestore();
  });

  it('scrolls to the end of the form after the keyboard is shown', async () => {
    const keyboard = mockKeyboard();
    const scrollToEnd = jest.spyOn(ScrollView.prototype, 'scrollToEnd');
    await render(form);

    await keyboard.emit('keyboardDidShow');

    expect(scrollToEnd).toHaveBeenCalledWith({ animated: true });
    scrollToEnd.mockRestore();
    keyboard.restore();
  });

  it('does not scroll on layout when the keyboard is hidden', async () => {
    const scrollToEnd = jest.spyOn(ScrollView.prototype, 'scrollToEnd');
    await render(form);

    // 只呼叫 ScrollView 自己的 onLayout；fireEvent 會往上冒泡到 KeyboardAvoidingView。
    await act(() => screen.getByTestId('auth-form-scroll').props.onLayout?.());
    await fireEvent(screen.getByTestId('auth-form-scroll'), 'contentSizeChange', 390, 500);

    expect(scrollToEnd).not.toHaveBeenCalled();
    scrollToEnd.mockRestore();
  });

  it('scrolls when the content grows while the keyboard is shown, and stops after it hides', async () => {
    const keyboard = mockKeyboard();
    const scrollToEnd = jest.spyOn(ScrollView.prototype, 'scrollToEnd');
    await render(form);

    await keyboard.emit('keyboardWillShow');
    await fireEvent(screen.getByTestId('auth-form-scroll'), 'contentSizeChange', 390, 500);
    expect(scrollToEnd).toHaveBeenCalledTimes(1);

    await keyboard.emit('keyboardWillHide');
    await fireEvent(screen.getByTestId('auth-form-scroll'), 'contentSizeChange', 390, 520);
    expect(scrollToEnd).toHaveBeenCalledTimes(1);
    scrollToEnd.mockRestore();
    keyboard.restore();
  });

  it('drops the bottom safe area inset while the keyboard is shown', async () => {
    const keyboard = mockKeyboard();
    await render(form);
    expect(paddingOf('auth-form-bottom').paddingBottom).toBe(66);

    await keyboard.emit('keyboardWillShow');
    expect(paddingOf('auth-form-bottom').paddingBottom).toBe(32);

    await keyboard.emit('keyboardWillHide');
    expect(paddingOf('auth-form-bottom').paddingBottom).toBe(66);
    keyboard.restore();
  });

  it('keeps the top safe area inset outside the scroll content', async () => {
    await render(form);

    expect(paddingOf('auth-form-background').paddingTop).toBe(62);
    expect(paddingOf('auth-form-scroll', 'contentContainerStyle').paddingTop).toBe(16);
  });

  it('removes the keyboard listeners on unmount', async () => {
    const keyboard = mockKeyboard();
    const { unmount } = await render(form);
    expect(keyboard.listeners.size).toBeGreaterThan(0);

    await unmount();

    expect(keyboard.listeners.size).toBe(0);
    keyboard.restore();
  });
});

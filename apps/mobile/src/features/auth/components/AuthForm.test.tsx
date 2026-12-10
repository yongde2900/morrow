import { fireEvent, render, screen } from '@testing-library/react-native';
import { Keyboard, ScrollView, Text, TextInput } from 'react-native';

import { AuthForm } from './AuthForm';

jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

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

  it('dismisses the keyboard when tapping outside the fields', async () => {
    const dismiss = jest.spyOn(Keyboard, 'dismiss');
    await render(<AuthForm title="登入" subtitle="副標" submitLabel="登入" pending={false} onSubmit={jest.fn()} />);

    await fireEvent.press(screen.getByTestId('auth-form-background'));

    expect(dismiss).toHaveBeenCalled();
    dismiss.mockRestore();
  });

  it('scrolls to the end of the form when the keyboard shrinks the visible area', async () => {
    const scrollToEnd = jest.spyOn(ScrollView.prototype, 'scrollToEnd');
    await render(<AuthForm title="登入" subtitle="副標" submitLabel="登入" pending={false} onSubmit={jest.fn()} />);

    await fireEvent(screen.getByTestId('auth-form-scroll'), 'layout');

    expect(scrollToEnd).toHaveBeenCalled();
    scrollToEnd.mockRestore();
  });
});

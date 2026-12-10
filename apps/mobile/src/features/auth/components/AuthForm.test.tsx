import { fireEvent, render, screen } from '@testing-library/react-native';
import { Text } from 'react-native';

import { AuthForm } from './AuthForm';

describe('AuthForm', () => {
  it('submits the trimmed email and the password', async () => {
    const onSubmit = jest.fn();
    await render(<AuthForm title="登入" submitLabel="登入" pending={false} onSubmit={onSubmit} />);

    await fireEvent.changeText(screen.getByLabelText('Email'), '  amy@example.com ');
    await fireEvent.changeText(screen.getByLabelText('密碼'), 'correct-horse');
    await fireEvent.press(screen.getByRole('button', { name: '登入' }));

    expect(onSubmit).toHaveBeenCalledWith('amy@example.com', 'correct-horse');
  });

  it('submits from the keyboard with the trimmed email and the password', async () => {
    const onSubmit = jest.fn();
    await render(<AuthForm title="登入" submitLabel="登入" pending={false} onSubmit={onSubmit} />);

    await fireEvent.changeText(screen.getByLabelText('Email'), '  amy@example.com ');
    await fireEvent.changeText(screen.getByLabelText('密碼'), 'correct-horse');
    await fireEvent(screen.getByLabelText('密碼'), 'submitEditing');

    expect(onSubmit).toHaveBeenCalledWith('amy@example.com', 'correct-horse');
  });

  it('does not submit from the keyboard while pending', async () => {
    const onSubmit = jest.fn();
    await render(<AuthForm title="登入" submitLabel="登入" pending onSubmit={onSubmit} />);

    await fireEvent(screen.getByLabelText('密碼'), 'submitEditing');

    expect(onSubmit).not.toHaveBeenCalled();
  });

  it('shows the error message', async () => {
    await render(<AuthForm title="登入" submitLabel="登入" pending={false} error="Email 或密碼不正確" onSubmit={jest.fn()} />);
    expect(screen.getByText('Email 或密碼不正確')).toBeTruthy();
  });

  it('disables submit while pending', async () => {
    const onSubmit = jest.fn();
    await render(<AuthForm title="登入" submitLabel="登入" pending onSubmit={onSubmit} />);
    await fireEvent.press(screen.getByRole('button', { name: '登入' }));
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it('renders the footer', async () => {
    await render(<AuthForm title="登入" submitLabel="登入" pending={false} onSubmit={jest.fn()} footer={<Text>還沒有帳號？</Text>} />);
    expect(screen.getByText('還沒有帳號？')).toBeTruthy();
  });
});

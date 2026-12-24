import { fireEvent, render, screen } from '@testing-library/react-native';

import { ApiError } from '@/api/fetcher';

import { NicknameForm } from './NicknameForm';

jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const mockMutate = jest.fn();
const mockMutation: { isPending: boolean; error: unknown } = { isPending: false, error: null };
jest.mock('../hooks/useUpdateNickname', () => ({
  useUpdateNickname: () => ({ ...mockMutation, mutate: mockMutate, reset: jest.fn() }),
}));

describe('NicknameForm', () => {
  beforeEach(() => {
    mockMutate.mockReset();
    mockMutation.isPending = false;
    mockMutation.error = null;
  });

  it('saves the trimmed nickname and calls onSaved', async () => {
    const onSaved = jest.fn();
    mockMutate.mockImplementation((_vars, options) => options.onSuccess());
    await render(<NicknameForm initial="Amy" onSaved={onSaved} />);

    expect(screen.getByLabelText('暱稱').props.value).toBe('Amy');
    await fireEvent.changeText(screen.getByLabelText('暱稱'), ' 小美 ');
    await fireEvent.press(screen.getByRole('button', { name: '儲存' }));

    expect(mockMutate).toHaveBeenCalledWith({ data: { nickname: '小美' } }, expect.anything());
    expect(onSaved).toHaveBeenCalled();
  });

  it('does not save an invalid nickname', async () => {
    await render(<NicknameForm initial="Amy" onSaved={jest.fn()} />);

    await fireEvent.changeText(screen.getByLabelText('暱稱'), '   ');
    await fireEvent.press(screen.getByRole('button', { name: '儲存' }));

    expect(mockMutate).not.toHaveBeenCalled();
    expect(screen.getByText('暱稱需要 1 到 30 個字')).toBeTruthy();
  });

  it.each([
    [new ApiError(422, 'INVALID_NICKNAME', 'backend title'), '暱稱需要 1 到 30 個字'],
    [new Error('boom'), '儲存失敗，請稍後再試'],
  ])('shows the server error (%#)', async (error, message) => {
    mockMutation.error = error;
    await render(<NicknameForm initial="Amy" onSaved={jest.fn()} />);

    expect(screen.getByText(message)).toBeTruthy();
  });
});

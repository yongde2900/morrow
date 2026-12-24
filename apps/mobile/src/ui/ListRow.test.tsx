import { fireEvent, render, screen } from '@testing-library/react-native';

import { ListRow } from './ListRow';

describe('ListRow', () => {
  it('is a button with its value when pressable', async () => {
    const onPress = jest.fn();
    await render(<ListRow label="暱稱" value="小美" onPress={onPress} />);

    await fireEvent.press(screen.getByRole('button', { name: /暱稱/ }));

    expect(onPress).toHaveBeenCalled();
    expect(screen.getByText('小美')).toBeTruthy();
  });

  it('is plain text without onPress', async () => {
    await render(<ListRow label="Email" value="amy@example.com" />);

    expect(screen.queryByRole('button')).toBeNull();
    expect(screen.getByText('amy@example.com')).toBeTruthy();
  });
});

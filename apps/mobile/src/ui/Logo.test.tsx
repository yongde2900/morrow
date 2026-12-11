import { render, screen } from '@testing-library/react-native';
import { StyleSheet } from 'react-native';

import { Logo } from './Logo';
import { fonts } from './theme';

describe('Logo', () => {
  it('renders the Morrow wordmark with the brand font', async () => {
    await render(<Logo />);

    expect(StyleSheet.flatten(screen.getByText('Morrow').props.style)).toMatchObject({ fontFamily: fonts.brand });
    expect(screen.getByLabelText('Morrow')).toBeTruthy();
  });
});

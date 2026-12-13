import { fireEvent, render, screen } from '@testing-library/react-native';
import * as WebBrowser from 'expo-web-browser';
import { Linking } from 'react-native';

import { ContactBar } from './ContactBar';

jest.mock('expo-web-browser', () => ({ openBrowserAsync: jest.fn(() => Promise.resolve()) }));
jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const openURL = jest.spyOn(Linking, 'openURL');
const all = { lineId: 'amber.mori', instagram: 'amber', phone: '+886912345678', bookingUrl: 'https://book.example.com/amber' };

const labels = () => screen.queryAllByRole('button').map((button) => button.props.accessibilityLabel);

beforeEach(() => {
  jest.clearAllMocks();
  openURL.mockResolvedValue(undefined);
});

describe('ContactBar', () => {
  it('shows the buttons in order under the designer name', async () => {
    await render(<ContactBar name="Amber" contact={all} isOwner={false} onEdit={jest.fn()} />);

    expect(screen.getByText('聯繫 Amber 預約')).toBeTruthy();
    expect(labels()).toEqual(['LINE', 'IG', '電話', '連結']);
  });

  it('shows only the filled contacts', async () => {
    await render(<ContactBar name="Amber" contact={{ phone: '0912345678', instagram: 'amber' }} isOwner={false} onEdit={jest.fn()} />);

    expect(labels()).toEqual(['IG', '電話']);
  });

  it.each([
    [all, 'LINE'],
    [{ phone: '0912345678', instagram: 'amber' }, 'IG'],
  ])('highlights the first button of %j', async (contact, label) => {
    await render(<ContactBar name="Amber" contact={contact} isOwner={false} onEdit={jest.fn()} />);

    expect(screen.getByTestId('primary-contact').props.accessibilityLabel).toBe(label);
  });

  it.each([
    ['LINE', 'https://line.me/ti/p/~amber.mori'],
    ['IG', 'https://instagram.com/amber'],
    ['電話', 'tel:+886912345678'],
  ])('opens %s', async (label, url) => {
    await render(<ContactBar name="Amber" contact={all} isOwner={false} onEdit={jest.fn()} />);

    await fireEvent.press(screen.getByRole('button', { name: label }));

    expect(openURL).toHaveBeenCalledWith(url);
    expect(WebBrowser.openBrowserAsync).not.toHaveBeenCalled();
  });

  it('opens the booking link in the in-app browser', async () => {
    await render(<ContactBar name="Amber" contact={all} isOwner={false} onEdit={jest.fn()} />);

    await fireEvent.press(screen.getByRole('button', { name: '連結' }));

    expect(WebBrowser.openBrowserAsync).toHaveBeenCalledWith('https://book.example.com/amber');
    expect(openURL).not.toHaveBeenCalled();
  });

  it('renders nothing for a customer when nothing is filled', async () => {
    await render(<ContactBar name="Amber" contact={{}} isOwner={false} onEdit={jest.fn()} />);

    expect(screen.toJSON()).toBeNull();
  });

  it('tells the owner nothing is filled and offers to edit', async () => {
    const onEdit = jest.fn();
    await render(<ContactBar name="Amber" contact={{}} isOwner onEdit={onEdit} />);

    expect(screen.getByText('還沒有聯繫方式')).toBeTruthy();
    await fireEvent.press(screen.getByRole('button', { name: '編輯' }));
    expect(onEdit).toHaveBeenCalled();
  });
});

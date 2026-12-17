import { fireEvent, render, screen } from '@testing-library/react-native';

import { ServicePickerSheet } from './ServicePickerSheet';

jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const services = [
  { id: 's1', name: '染髮', price: 3200, priceIsStarting: true },
  { id: 's2', name: '剪髮', price: 800, priceIsStarting: false },
];

describe('ServicePickerSheet', () => {
  it('lists the services with prices and a no-link option', async () => {
    await render(<ServicePickerSheet services={services} onSelect={jest.fn()} onClose={jest.fn()} />);
    expect(screen.getByRole('button', { name: '不關聯' })).toBeTruthy();
    expect(screen.getByText('染髮')).toBeTruthy();
    expect(screen.getByText('NT$ 3,200 起')).toBeTruthy();
    expect(screen.getByText('NT$ 800')).toBeTruthy();
  });

  it('selects a service', async () => {
    const onSelect = jest.fn();
    await render(<ServicePickerSheet services={services} onSelect={onSelect} onClose={jest.fn()} />);
    await fireEvent.press(screen.getByRole('button', { name: /剪髮/ }));
    expect(onSelect).toHaveBeenCalledWith('s2');
  });

  it('selects no service', async () => {
    const onSelect = jest.fn();
    await render(<ServicePickerSheet services={services} selectedId="s1" onSelect={onSelect} onClose={jest.fn()} />);
    await fireEvent.press(screen.getByRole('button', { name: '不關聯' }));
    expect(onSelect).toHaveBeenCalledWith(undefined);
  });

  it('marks the selected service', async () => {
    await render(<ServicePickerSheet services={services} selectedId="s1" onSelect={jest.fn()} onClose={jest.fn()} />);
    expect(screen.getByRole('button', { name: /染髮/ }).props.accessibilityState).toMatchObject({ selected: true });
    expect(screen.getByRole('button', { name: '不關聯' }).props.accessibilityState).toMatchObject({ selected: false });
  });

  it('closes', async () => {
    const onClose = jest.fn();
    await render(<ServicePickerSheet services={services} onSelect={jest.fn()} onClose={onClose} />);
    await fireEvent.press(screen.getByRole('button', { name: '關閉' }));
    expect(onClose).toHaveBeenCalled();
  });
});

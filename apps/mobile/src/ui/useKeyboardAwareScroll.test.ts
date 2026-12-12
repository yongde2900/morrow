import { act, renderHook } from '@testing-library/react-native';
import { Keyboard, type EmitterSubscription, type KeyboardEventName } from 'react-native';

import { useKeyboardAwareScroll } from './useKeyboardAwareScroll';

jest.mock('react-native-safe-area-context', () => ({
  useSafeAreaInsets: () => ({ top: 62, bottom: 34, left: 0, right: 0 }),
}));

const listeners = new Map<KeyboardEventName, () => void>();
const emit = (name: KeyboardEventName) => act(() => listeners.get(name)?.());
const scrollToEnd = jest.fn();

async function renderScrollHook() {
  const hook = await renderHook(() => useKeyboardAwareScroll());
  hook.result.current.scrollRef.current = { scrollToEnd } as never;
  return hook;
}

describe('useKeyboardAwareScroll', () => {
  beforeEach(() => {
    listeners.clear();
    scrollToEnd.mockReset();
    jest.spyOn(Keyboard, 'addListener').mockImplementation((name, listener) => {
      listeners.set(name, listener as () => void);
      return { remove: () => listeners.delete(name) } as unknown as EmitterSubscription;
    });
  });
  afterEach(() => jest.restoreAllMocks());

  it('keeps the bottom safe area inset only while the keyboard is hidden', async () => {
    const { result } = await renderScrollHook();
    expect(result.current).toMatchObject({ keyboardVisible: false, bottomPadding: 66 });

    await emit('keyboardWillShow');
    expect(result.current).toMatchObject({ keyboardVisible: true, bottomPadding: 32 });

    await emit('keyboardWillHide');
    expect(result.current).toMatchObject({ keyboardVisible: false, bottomPadding: 66 });
  });

  it('scrolls to the end once the keyboard is shown', async () => {
    await renderScrollHook();

    await emit('keyboardDidShow');

    expect(scrollToEnd).toHaveBeenCalledWith({ animated: true });
  });

  it('follows content size changes only while the keyboard is shown', async () => {
    const { result } = await renderScrollHook();
    await act(async () => result.current.onContentSizeChange());
    expect(scrollToEnd).not.toHaveBeenCalled();

    await emit('keyboardWillShow');
    await act(async () => result.current.onContentSizeChange());
    expect(scrollToEnd).toHaveBeenCalledWith({ animated: false });
  });

  it('removes the keyboard listeners on unmount', async () => {
    const { unmount } = await renderScrollHook();
    expect(listeners.size).toBe(3);

    await unmount();

    expect(listeners.size).toBe(0);
  });
});

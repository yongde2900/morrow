import { render, screen } from '@testing-library/react-native';

import WorkScreen from '@/app/(app)/works/[id]';

jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);
jest.mock('expo-router', () => ({
  useIsFocused: () => true,
  useLocalSearchParams: () => ({ id: 'w1' }),
  useRouter: () => ({ canGoBack: () => true, back: jest.fn(), replace: jest.fn(), push: jest.fn() }),
}));
jest.mock('expo-video', () => ({ useVideoPlayer: jest.fn(), VideoView: () => null }));

const mockUseWork = jest.fn();
jest.mock('@/features/work/hooks/useWork', () => ({ useWork: () => mockUseWork() }));

describe('work screen', () => {
  it('says the work is gone on a 404', async () => {
    mockUseWork.mockReturnValue({ work: undefined, notFound: true, isLoading: false });

    await render(<WorkScreen />);

    expect(screen.getByText('這支作品已經看不到了')).toBeTruthy();
  });
});

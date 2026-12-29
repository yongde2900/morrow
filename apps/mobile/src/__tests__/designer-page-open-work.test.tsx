import { fireEvent, render, screen } from '@testing-library/react-native';

import DesignerPage from '@/app/(app)/designers/[id]';
import type { Work } from '@/api/gen/models';

const mockRouter = { push: jest.fn(), replace: jest.fn(), back: jest.fn(), canGoBack: jest.fn() };
jest.mock('expo-router', () => ({
  useRouter: () => mockRouter,
  useLocalSearchParams: () => ({ id: 'u1' }),
}));
jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

const mockUseCurrentUser = jest.fn();
jest.mock('@/features/auth/hooks/useAuthActions', () => ({ useCurrentUser: () => mockUseCurrentUser() }));
jest.mock('@/features/designer/hooks/useDesignerProfile', () => ({
  useDesignerProfile: () => ({ profile: { userId: 'u1', displayName: 'Amber', skills: [], services: [] }, notFound: false, isLoading: false }),
}));
const mockUseWorkList = jest.fn();
jest.mock('@/features/work/hooks/useWorkList', () => ({ useWorkList: (...args: unknown[]) => mockUseWorkList(...args) }));

// 換掉 WorkGrid，才能點到真正的格子不讓點的狀態；頁面只該靠 onOpen 的 id 決定路由。
jest.mock('@/features/work/components/WorkGrid', () => {
  const { Pressable, Text } = require('react-native');
  return {
    WorkGrid: ({ works, onOpen }: { works: { id: string }[]; onOpen: (id: string) => void }) =>
      works.map((work) => (
        <Pressable key={work.id} accessibilityLabel={`open-${work.id}`} onPress={() => onOpen(work.id)}>
          <Text>{work.id}</Text>
        </Pressable>
      )),
  };
});

const work = (id: string, status: Work['status']): Work => ({
  id,
  status,
  description: '',
  tags: [],
  createdAt: '2026-12-01T00:00:00Z',
  designer: { userId: 'u1', displayName: 'Amber' },
});

beforeEach(() => {
  jest.clearAllMocks();
  mockUseCurrentUser.mockReturnValue({ user: { id: 'u1' }, isLoading: false });
  mockUseWorkList.mockReturnValue({
    works: [work('w1', 'published'), work('w2', 'processing'), work('w3', 'failed'), work('w4', 'hidden')],
    fetchNextPage: jest.fn(),
    hasNextPage: false,
    isFetchingNextPage: false,
    isLoading: false,
  });
});

describe('designer page opening a work', () => {
  it('opens a published work as a feed starting at it', async () => {
    await render(<DesignerPage />);

    await fireEvent.press(screen.getByLabelText('open-w1'));

    expect(mockRouter.push).toHaveBeenCalledWith('/designers/u1/works?start=w1');
  });

  it.each([['w2'], ['w3'], ['w4']])('opens %s, which is not published, as a single work', async (id) => {
    await render(<DesignerPage />);

    await fireEvent.press(screen.getByLabelText(`open-${id}`));

    expect(mockRouter.push).toHaveBeenCalledWith(`/works/${id}`);
  });
});

import { fireEvent, render, screen } from '@testing-library/react-native';

import RegisterScreen from '@/app/(auth)/register';

const mockRouter = { dismissTo: jest.fn(), push: jest.fn(), replace: jest.fn(), back: jest.fn(), canGoBack: () => true };

jest.mock('expo-router', () => ({
  useRouter: () => mockRouter,
  Link: ({ children }: { children: unknown }) => children,
}));
jest.mock('@/features/auth/hooks/useAuthActions', () => ({
  useSignUp: () => ({ mutate: jest.fn(), isPending: false, error: null }),
}));
jest.mock('react-native-safe-area-context', () => require('react-native-safe-area-context/jest/mock').default);

describe('RegisterScreen', () => {
  it('returns to the login screen instead of pushing another one', async () => {
    await render(<RegisterScreen />);

    await fireEvent.press(screen.getByText('已經有帳號？登入'));

    expect(mockRouter.dismissTo).toHaveBeenCalledWith('/login');
    expect(mockRouter.push).not.toHaveBeenCalled();
  });
});

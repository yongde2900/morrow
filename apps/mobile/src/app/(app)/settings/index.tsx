import Constants from 'expo-constants';
import { useRouter } from 'expo-router';
import { ScrollView, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { SettingsList } from '@/features/auth/components/SettingsList';
import { useCurrentUser, useSignOut } from '@/features/auth/hooks/useAuthActions';
import { BackButton } from '@/ui/BackButton';
import { colors } from '@/ui/theme';

export default function SettingsScreen() {
  const router = useRouter();
  const insets = useSafeAreaInsets();
  const { user } = useCurrentUser();
  const signOut = useSignOut();
  const goBack = () => (router.canGoBack() ? router.back() : router.replace('/me'));

  return (
    <View style={styles.screen}>
      <ScrollView contentContainerStyle={{ paddingTop: insets.top, paddingBottom: insets.bottom + 24 }}>
        <View style={styles.header}>
          <BackButton onPress={goBack} />
        </View>
        <SettingsList
          user={user}
          version={Constants.expoConfig?.version}
          onEditNickname={() => router.push('/settings/nickname')}
          onSignOut={signOut}
          onDeleteAccount={() => router.push('/account/delete')}
        />
      </ScrollView>
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.ground },
  header: { paddingHorizontal: 24, marginBottom: 16, alignItems: 'flex-start' },
});

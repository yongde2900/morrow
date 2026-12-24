import { useIsFocused, useRouter } from 'expo-router';
import { useBottomTabBarHeight } from 'expo-router/js-tabs';
import { StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { FeedPager } from '@/features/feed/components/FeedPager';
import { useFeed } from '@/features/feed/hooks/useFeed';
import { WorkInfo } from '@/features/work/components/WorkInfo';
import { colors, fonts } from '@/ui/theme';

export default function FeedScreen() {
  const router = useRouter();
  const insets = useSafeAreaInsets();
  const active = useIsFocused();
  const tabBarHeight = useBottomTabBarHeight();
  const source = useFeed();

  return (
    <View style={styles.screen}>
      <FeedPager
        source={source}
        active={active}
        header={
          <Text pointerEvents="none" style={[styles.brand, { top: insets.top + 8 }]}>
            Morrow
          </Text>
        }
        bottomInset={tabBarHeight}
        renderOverlay={(work, { expanded, onToggleExpanded, bottomInset }) => {
          const open = () => router.push(`/designers/${work.designer.userId}`);
          return (
            <WorkInfo
              work={work}
              expanded={expanded}
              onToggleExpanded={onToggleExpanded}
              bottomInset={bottomInset}
              onOpenDesigner={open}
              onContact={open}
            />
          );
        }}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.ink },
  // 壓在影片上，用白字；ui/Logo 是深色字，不能直接用。
  brand: { position: 'absolute', left: 24, fontFamily: fonts.brand, fontSize: 24, color: colors.onAccent },
});

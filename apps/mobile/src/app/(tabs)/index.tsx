import { useIsFocused, useRouter } from 'expo-router';
import { StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { FeedPager } from '@/features/feed/components/FeedPager';
import { WorkInfo } from '@/features/work/components/WorkInfo';
import { colors, fonts } from '@/ui/theme';

// NativeTabs 沒有 useBottomTabBarHeight，用 iOS 分頁列的高度（49）加上底部 safe area。Android 還沒處理（docs/android.md）。
const tabBarHeight = 49;

export default function FeedScreen() {
  const router = useRouter();
  const insets = useSafeAreaInsets();
  const active = useIsFocused();

  return (
    <View style={styles.screen}>
      <FeedPager
        active={active}
        header={
          <Text pointerEvents="none" style={[styles.brand, { top: insets.top + 8 }]}>
            Morrow
          </Text>
        }
        bottomInset={insets.bottom + tabBarHeight}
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

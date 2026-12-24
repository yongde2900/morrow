import { useRouter } from 'expo-router';
import { useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { useCurrentUser } from '@/features/auth/hooks/useAuthActions';
import { ManageWorkList } from '@/features/work/components/ManageWorkList';
import { WorkActionSheet } from '@/features/work/components/WorkActionSheet';
import { type ManageFilter, useManagedWorks, useWorkActions, workActionError } from '@/features/work/hooks/useManageWorks';
import { BackButton } from '@/ui/BackButton';
import { colors, fonts } from '@/ui/theme';

export default function ManageWorksScreen() {
  const router = useRouter();
  const insets = useSafeAreaInsets();
  const { user } = useCurrentUser();
  const [filter, setFilter] = useState<ManageFilter>('all');
  const [selectedId, setSelectedId] = useState<string>();
  const list = useManagedWorks(filter);
  const { update, remove } = useWorkActions(user?.id);
  const selected = list.works.find((work) => work.id === selectedId);
  const pending = update.isPending || remove.isPending;
  const error = update.error ?? remove.error;

  const close = () => {
    setSelectedId(undefined);
    update.reset();
    remove.reset();
  };
  const run = (action: () => Promise<unknown>) => {
    action().then(close, () => undefined); // 失敗時選單留著顯示錯誤
  };

  return (
    <View testID="manage-screen" style={[styles.screen, { paddingTop: insets.top }]}>
      <View style={styles.header}>
        <BackButton onPress={() => (router.canGoBack() ? router.back() : router.replace('/'))} />
        <Text accessibilityRole="header" style={styles.title}>
          作品管理
        </Text>
        <Pressable accessibilityRole="button" style={styles.upload} onPress={() => router.push('/works/new')}>
          <Text style={styles.uploadText}>上傳</Text>
        </Pressable>
      </View>
      <ManageWorkList
        filter={filter}
        onChangeFilter={setFilter}
        works={list.works}
        isLoading={list.isLoading}
        onEndReached={() => {
          if (list.hasNextPage && !list.isFetchingNextPage) void list.fetchNextPage();
        }}
        onOpenActions={(work) => setSelectedId(work.id)}
        onUpload={() => router.push('/works/new')}
      />
      {selected ? (
        <WorkActionSheet
          work={selected}
          pending={pending}
          error={error ? workActionError(error) : undefined}
          onPin={(pinned) => run(() => update.mutateAsync({ workId: selected.id, data: { pinned } }))}
          onUnlist={(unlisted) => run(() => update.mutateAsync({ workId: selected.id, data: { unlisted } }))}
          onDelete={() => run(() => remove.mutateAsync({ workId: selected.id }))}
          onClose={close}
        />
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.ground },
  header: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', paddingHorizontal: 24, paddingBottom: 8 },
  title: { fontFamily: fonts.bold, fontSize: 20, color: colors.ink },
  upload: { height: 36, paddingHorizontal: 16, borderRadius: 18, backgroundColor: colors.accent, alignItems: 'center', justifyContent: 'center' },
  uploadText: { fontFamily: fonts.bold, fontSize: 14, color: colors.onAccent },
});

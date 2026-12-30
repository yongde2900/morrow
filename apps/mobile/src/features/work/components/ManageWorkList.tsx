import { ActivityIndicator, FlatList, Image, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';

import type { Work } from '@/api/gen/models';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { colors, fonts } from '@/ui/theme';

import type { ManageFilter } from '../hooks/useManageWorks';
import { visibility, visibilityLabel, workName } from '../visibility';

type Props = {
  filter: ManageFilter;
  onChangeFilter: (filter: ManageFilter) => void;
  works: Work[];
  isLoading: boolean;
  error?: string;
  onRetry: () => void;
  onEndReached: () => void;
  onOpenActions: (work: Work) => void;
  onUpload: () => void;
};

const filters: { value: ManageFilter; label: string }[] = [
  { value: 'all', label: '全部' },
  { value: 'published', label: '已發布' },
  { value: 'draft', label: '草稿' },
  { value: 'unlisted', label: '已下架' },
  { value: 'hidden', label: '被管理員下架' },
];

// ManageWorkList 是作品管理頁（D4）的清單：篩選鈕、每一列、空狀態。不呼叫 API，資料和操作由頁面傳入。
export function ManageWorkList({ filter, onChangeFilter, works, isLoading, error, onRetry, onEndReached, onOpenActions, onUpload }: Props) {
  return (
    <FlatList
      testID="manage-list"
      data={works}
      keyExtractor={(work) => work.id}
      onEndReached={onEndReached}
      onEndReachedThreshold={0.5}
      ListHeaderComponent={
        <ScrollView testID="manage-filters" horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.filters}>
          {filters.map(({ value, label }) => {
            const selected = value === filter;
            return (
              <Pressable
                key={value}
                accessibilityRole="button"
                accessibilityLabel={label}
                accessibilityState={{ selected }}
                style={[styles.filter, selected && styles.filterSelected]}
                onPress={() => onChangeFilter(value)}>
                <Text style={[styles.filterText, selected && styles.filterTextSelected]}>{label}</Text>
              </Pressable>
            );
          })}
        </ScrollView>
      }
      ListEmptyComponent={
        isLoading ? (
          <ActivityIndicator testID="manage-loading" color={colors.muted} style={styles.empty} />
        ) : error ? (
          <View style={styles.empty}>
            <Text style={styles.emptyText}>{error}</Text>
            <PrimaryButton label="重試" disabled={false} onPress={onRetry} />
          </View>
        ) : filter === 'all' ? (
          <View style={styles.empty}>
            <Text style={styles.emptyText}>這裡還沒有作品</Text>
            <PrimaryButton label="上傳第一支作品" disabled={false} onPress={onUpload} />
          </View>
        ) : (
          <View style={styles.empty}>
            <Text style={styles.emptyText}>沒有符合的作品</Text>
          </View>
        )
      }
      renderItem={({ item }) => <Row work={item} onOpenActions={onOpenActions} />}
    />
  );
}

function Row({ work, onOpenActions }: { work: Work; onOpenActions: (work: Work) => void }) {
  const v = visibility(work);
  const faded = v === 'unlisted' || v === 'hidden';
  const name = workName(work);
  return (
    <View style={styles.row}>
      <View style={styles.thumb}>
        {work.coverUrl && v !== 'processing' && v !== 'failed' ? (
          <Image testID={`manage-cover-${work.id}`} source={{ uri: work.coverUrl }} style={[styles.cover, faded && styles.faded]} />
        ) : null}
      </View>
      <View style={styles.info}>
        <Text style={styles.name} numberOfLines={2}>
          {name}
        </Text>
        {work.service ? <Text style={styles.meta}>關聯服務：{work.service.name}</Text> : null}
        {work.tags.length > 0 ? <Text style={styles.meta}>{work.tags.map((tag) => `#${tag.name}`).join(' ')}</Text> : null}
        {work.pinned === true ? <Text style={styles.pin}>置頂</Text> : null}
      </View>
      <View style={styles.side}>
        <View testID={`work-status-${work.id}`} style={[styles.status, v === 'public' && styles.statusPublic, v === 'draft' && styles.statusDraft]}>
          <Text style={[styles.statusText, v === 'public' && styles.statusTextPublic]}>{visibilityLabel[v]}</Text>
        </View>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={`更多操作：${name}`}
          style={styles.more}
          onPress={() => onOpenActions(work)}>
          <Text style={styles.moreText} accessibilityElementsHidden importantForAccessibility="no-hide-descendants">
            ⋯
          </Text>
        </Pressable>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  filters: { paddingHorizontal: 16, paddingVertical: 12, gap: 8 },
  filter: {
    minHeight: 36,
    paddingHorizontal: 14,
    borderRadius: 18,
    borderWidth: 1,
    borderColor: colors.border,
    backgroundColor: colors.surface,
    justifyContent: 'center',
  },
  filterSelected: { backgroundColor: colors.ink, borderColor: colors.ink },
  filterText: { fontFamily: fonts.medium, fontSize: 14, color: colors.ink },
  filterTextSelected: { color: colors.onAccent },
  empty: { paddingHorizontal: 24, paddingVertical: 48, gap: 16, alignItems: 'stretch' },
  emptyText: { fontFamily: fonts.regular, fontSize: 16, lineHeight: 24, color: colors.muted, textAlign: 'center' },
  row: { paddingHorizontal: 16, paddingVertical: 10, flexDirection: 'row', gap: 12, borderBottomWidth: 1, borderBottomColor: colors.divider },
  thumb: { width: 56, height: 100, borderRadius: 8, overflow: 'hidden', backgroundColor: colors.divider },
  cover: { width: '100%', height: '100%' },
  faded: { opacity: 0.45 },
  info: { flex: 1, gap: 4 },
  name: { fontFamily: fonts.bold, fontSize: 16, lineHeight: 24, color: colors.ink },
  meta: { fontFamily: fonts.regular, fontSize: 13, lineHeight: 18, color: colors.muted },
  pin: { fontFamily: fonts.medium, fontSize: 13, color: colors.accent },
  side: { alignItems: 'flex-end', justifyContent: 'space-between' },
  status: { paddingHorizontal: 10, paddingVertical: 4, borderRadius: 12, backgroundColor: colors.divider },
  statusPublic: { backgroundColor: colors.chip },
  statusDraft: { backgroundColor: colors.draftChip },
  statusText: { fontFamily: fonts.medium, fontSize: 12, color: colors.muted },
  statusTextPublic: { color: colors.accent },
  more: { width: 44, height: 44, marginRight: -8, alignItems: 'center', justifyContent: 'center' },
  moreText: { fontFamily: fonts.bold, fontSize: 22, color: colors.ink },
});

import { ActivityIndicator, Image, Pressable, StyleSheet, Text, View } from 'react-native';

import type { Work } from '@/api/gen/models';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { colors, fonts } from '@/ui/theme';

import { failureReasonText } from '../format';

type Props = {
  works: Work[];
  isOwner: boolean;
  onOpen: (id: string) => void;
  onUpload: () => void;
};

// WorkGrid 是設計師頁的作品分頁：三欄、9:16 封面。已發布和已下架（只有本人看得到）的作品能點開；處理中、失敗的不能。
// 沒有 onEndReached：它放在設計師頁的 ScrollView 裡，載入下一頁由頁面的捲動事件觸發。
export function WorkGrid({ works, isOwner, onOpen, onUpload }: Props) {
  if (works.length === 0) {
    return isOwner ? (
      <View style={styles.empty}>
        <Text style={styles.emptyText}>這裡還沒有作品</Text>
        <PrimaryButton label="上傳第一支作品" disabled={false} onPress={onUpload} />
      </View>
    ) : (
      <Text style={styles.emptyText}>還沒有作品</Text>
    );
  }

  return (
    <View style={styles.wrap}>
      {isOwner ? (
        <Pressable accessibilityRole="button" accessibilityLabel="上傳作品" style={styles.upload} onPress={onUpload}>
          <Text style={styles.uploadText}>上傳作品</Text>
        </Pressable>
      ) : null}
      <View style={styles.grid}>
        {works.map((work) => (
          <Tile key={work.id} work={work} onOpen={onOpen} />
        ))}
      </View>
    </View>
  );
}

function Tile({ work, onOpen }: { work: Work; onOpen: (id: string) => void }) {
  const hidden = work.status === 'hidden';
  // 已發布和已下架有影片可以播（已下架的是只有本人拿得到的簽章網址）；處理中、失敗沒有。
  const openable = work.status === 'published' || hidden;
  const name = work.description || '作品';
  return (
    <Pressable
      testID={`work-${work.id}`}
      disabled={!openable}
      accessibilityRole={openable ? 'button' : undefined}
      accessibilityLabel={openable ? (hidden ? `已下架：${name}` : name) : undefined}
      style={styles.tile}
      onPress={() => onOpen(work.id)}>
      <View style={styles.cell}>
        {work.coverUrl ? (
          <Image
            testID={`work-cover-${work.id}`}
            source={{ uri: work.coverUrl }}
            style={[StyleSheet.absoluteFill, hidden && styles.fadedCover]}
          />
        ) : null}
        {work.status === 'processing' ? (
          <>
            <ActivityIndicator testID={`work-spinner-${work.id}`} color={colors.muted} />
            <Text style={styles.status}>處理中</Text>
          </>
        ) : null}
        {work.status === 'failed' ? (
          <>
            <Text style={styles.status}>處理失敗</Text>
            {work.failureReason ? <Text style={styles.reason}>{failureReasonText(work.failureReason)}</Text> : null}
          </>
        ) : null}
        {work.status === 'hidden' ? (
          <>
            <Text style={styles.status}>已下架</Text>
            {work.hiddenReason ? <Text style={styles.reason}>{work.hiddenReason}</Text> : null}
          </>
        ) : null}
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  wrap: { marginTop: 16, gap: 12 },
  empty: { marginTop: 32, gap: 16 },
  emptyText: { marginTop: 32, textAlign: 'center', fontFamily: fonts.regular, fontSize: 14, lineHeight: 22, color: colors.muted },
  upload: { height: 44, borderRadius: 22, borderWidth: 1, borderColor: colors.accent, alignItems: 'center', justifyContent: 'center' },
  uploadText: { fontFamily: fonts.medium, fontSize: 14, color: colors.ink },
  grid: { flexDirection: 'row', flexWrap: 'wrap' },
  tile: { width: '33.3333%', aspectRatio: 9 / 16, padding: 1 },
  cell: { flex: 1, backgroundColor: colors.chip, alignItems: 'center', justifyContent: 'center', gap: 4, padding: 6, overflow: 'hidden' },
  fadedCover: { opacity: 0.45 }, // 畫布 D4：已下架的封面半透明
  status: { fontFamily: fonts.medium, fontSize: 12, color: colors.ink, textAlign: 'center' },
  reason: { fontFamily: fonts.regular, fontSize: 11, lineHeight: 16, color: colors.muted, textAlign: 'center' },
});

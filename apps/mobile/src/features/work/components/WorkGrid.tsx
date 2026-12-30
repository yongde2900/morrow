import { ActivityIndicator, Image, Pressable, StyleSheet, Text, View } from 'react-native';

import type { Work } from '@/api/gen/models';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { colors, fonts } from '@/ui/theme';

import { failureReasonText } from '../format';
import { visibility, visibilityLabel, workName } from '../visibility';

type Props = {
  works: Work[];
  isOwner: boolean;
  onOpen: (id: string) => void;
  onUpload: () => void;
  onManage: () => void;
};

// WorkGrid 是設計師頁的作品分頁：三欄、9:16 封面。已發布、兩種下架和草稿（只有本人看得到）的作品能點開；處理中、失敗的不能。草稿要有影片時長（轉檔完成）才能點。
// 沒有 onEndReached：它放在設計師頁的 ScrollView 裡，載入下一頁由頁面的捲動事件觸發。
export function WorkGrid({ works, isOwner, onOpen, onUpload, onManage }: Props) {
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
        <View style={styles.actions}>
          <Pressable accessibilityRole="button" accessibilityLabel="上傳作品" style={styles.upload} onPress={onUpload}>
            <Text style={styles.uploadText}>上傳作品</Text>
          </Pressable>
          <Pressable accessibilityRole="button" accessibilityLabel="管理作品" style={styles.upload} onPress={onManage}>
            <Text style={styles.uploadText}>管理作品</Text>
          </Pressable>
        </View>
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
  const v = visibility(work);
  const faded = v === 'unlisted' || v === 'hidden' || v === 'draft';
  // 已發布、兩種下架、轉檔完成的草稿有影片可以播（非公開的是只有本人拿得到的簽章網址）；處理中、失敗、轉檔中的草稿沒有。
  const openable = v === 'public' || v === 'unlisted' || v === 'hidden' || (v === 'draft' && work.durationMs != null);
  const name = workName(work);
  return (
    <Pressable
      testID={`work-${work.id}`}
      disabled={!openable}
      accessibilityRole={openable ? 'button' : undefined}
      accessibilityLabel={openable ? (v === 'public' ? name : `${visibilityLabel[v]}：${name}`) : undefined}
      style={styles.tile}
      onPress={() => onOpen(work.id)}>
      <View style={styles.cell}>
        {work.coverUrl ? (
          <Image
            testID={`work-cover-${work.id}`}
            source={{ uri: work.coverUrl }}
            style={[StyleSheet.absoluteFill, faded && styles.fadedCover]}
          />
        ) : null}
        {work.pinned === true ? (
          <View style={styles.pin}>
            <Text style={styles.pinText}>置頂</Text>
          </View>
        ) : null}
        {v === 'processing' || (v === 'draft' && work.durationMs == null) ? <ActivityIndicator testID={`work-spinner-${work.id}`} color={colors.muted} /> : null}
        {v !== 'public' ? <Text style={styles.status}>{visibilityLabel[v]}</Text> : null}
        {v === 'failed' && work.failureReason ? <Text style={styles.reason}>{failureReasonText(work.failureReason)}</Text> : null}
        {v === 'hidden' && work.hiddenReason ? <Text style={styles.reason}>{work.hiddenReason}</Text> : null}
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  wrap: { marginTop: 16, gap: 12 },
  empty: { marginTop: 32, gap: 16 },
  emptyText: { marginTop: 32, textAlign: 'center', fontFamily: fonts.regular, fontSize: 14, lineHeight: 22, color: colors.muted },
  actions: { flexDirection: 'row', gap: 12 },
  upload: { flex: 1, height: 44, borderRadius: 22, borderWidth: 1, borderColor: colors.accent, alignItems: 'center', justifyContent: 'center' },
  uploadText: { fontFamily: fonts.medium, fontSize: 14, color: colors.ink },
  grid: { flexDirection: 'row', flexWrap: 'wrap' },
  tile: { width: '33.3333%', aspectRatio: 9 / 16, padding: 1 },
  cell: { flex: 1, backgroundColor: colors.chip, alignItems: 'center', justifyContent: 'center', gap: 4, padding: 6, overflow: 'hidden' },
  pin: { position: 'absolute', top: 6, left: 6, paddingHorizontal: 6, paddingVertical: 2, borderRadius: 4, backgroundColor: colors.accent },
  pinText: { fontFamily: fonts.bold, fontSize: 10, color: colors.onAccent },
  fadedCover: { opacity: 0.45 }, // 畫布 D4：已下架的封面半透明
  status: { fontFamily: fonts.medium, fontSize: 12, color: colors.ink, textAlign: 'center' },
  reason: { fontFamily: fonts.regular, fontSize: 11, lineHeight: 16, color: colors.muted, textAlign: 'center' },
});

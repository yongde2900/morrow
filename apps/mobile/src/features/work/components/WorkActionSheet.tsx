import { Alert, Pressable, StyleSheet, Text, View } from 'react-native';
import Animated, { SlideInDown } from 'react-native-reanimated';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import type { Work } from '@/api/gen/models';
import { colors, fonts } from '@/ui/theme';

import { visibility, visibilityLabel, workName } from '../visibility';

type Props = {
  work: Work;
  pending: boolean;
  error?: string;
  onEdit: () => void;
  onPublish: () => void;
  onPin: (pinned: boolean) => void;
  onUnlist: (unlisted: boolean) => void;
  onDelete: () => void; // 已經確認過才呼叫
  onClose: () => void;
};

// WorkActionSheet 是一支作品的操作選單：做法和 ServicePickerSheet 一樣，疊在畫面上、從底部滑出，不用原生 modal。
export function WorkActionSheet({ work, pending, error, onEdit, onPublish, onPin, onUnlist, onDelete, onClose }: Props) {
  const insets = useSafeAreaInsets();
  const v = visibility(work);
  // 處理中、失敗的作品沒有可播的影片，選不了封面；草稿要轉檔完成（有影片時長）才有影片可選。
  const editable = v === 'public' || v === 'unlisted' || v === 'hidden' || (v === 'draft' && work.durationMs != null);

  const confirmDelete = () =>
    Alert.alert('刪除這支作品？', '刪除後無法復原，影片也會一起刪除。', [
      { text: '取消', style: 'cancel' },
      { text: '刪除', style: 'destructive', onPress: onDelete },
    ]);

  const option = (label: string, onPress: () => void, destructive = false) => (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ disabled: pending }}
      disabled={pending}
      style={[styles.row, pending && styles.disabled]}
      onPress={onPress}>
      <Text style={[styles.label, destructive && styles.destructive]}>{label}</Text>
    </Pressable>
  );

  return (
    <View style={[StyleSheet.absoluteFill, styles.overlay, { paddingTop: insets.top + 16 }]} accessibilityViewIsModal>
      <View style={[StyleSheet.absoluteFill, styles.backdrop]} />
      <Animated.View entering={SlideInDown.duration(250)} style={[styles.sheet, { paddingBottom: insets.bottom + 16 }]}>
        <View style={styles.grabber} />
        <View style={styles.heading}>
          <View style={styles.titles}>
            <Text accessibilityRole="header" style={styles.title} numberOfLines={2}>
              {workName(work)}
            </Text>
            <Text style={styles.subtitle}>
              {work.service ? `${visibilityLabel[v]} · 關聯服務：${work.service.name}` : visibilityLabel[v]}
            </Text>
          </View>
          <Pressable accessibilityRole="button" accessibilityLabel="關閉" style={styles.close} onPress={onClose}>
            <Text style={styles.closeText} accessibilityElementsHidden importantForAccessibility="no-hide-descendants">
              ✕
            </Text>
          </Pressable>
        </View>
        {v === 'hidden' && work.hiddenReason ? <Text style={styles.reason}>下架原因：{work.hiddenReason}</Text> : null}
        {error ? (
          <Text accessibilityRole="alert" style={styles.error}>
            {error}
          </Text>
        ) : null}
        {editable ? option('編輯作品', onEdit) : null}
        {v === 'draft' ? option('發布作品', onPublish) : null}
        {v === 'public'
          ? work.pinned === true
            ? option('取消置頂', () => onPin(false))
            : option('置頂到個人頁最前面', () => onPin(true))
          : null}
        {v === 'public' ? option('下架（顧客暫時看不到）', () => onUnlist(true)) : null}
        {v === 'unlisted' ? option('重新上架', () => onUnlist(false)) : null}
        {option('刪除作品', confirmDelete, true)}
      </Animated.View>
    </View>
  );
}

const styles = StyleSheet.create({
  overlay: { justifyContent: 'flex-end' },
  backdrop: { backgroundColor: colors.ink, opacity: 0.4 },
  sheet: { paddingTop: 12, borderTopLeftRadius: 24, borderTopRightRadius: 24, backgroundColor: colors.ground },
  grabber: { alignSelf: 'center', width: 36, height: 4, borderRadius: 2, backgroundColor: colors.border },
  heading: { marginTop: 12, paddingHorizontal: 24, flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 12 },
  titles: { flex: 1 },
  title: { fontFamily: fonts.bold, fontSize: 20, lineHeight: 28, color: colors.ink },
  subtitle: { fontFamily: fonts.regular, fontSize: 13, lineHeight: 18, color: colors.muted },
  close: { width: 44, height: 44, marginRight: -10, alignItems: 'center', justifyContent: 'center' },
  closeText: { fontSize: 20, color: colors.ink },
  reason: { marginTop: 8, paddingHorizontal: 24, fontFamily: fonts.regular, fontSize: 14, lineHeight: 20, color: colors.muted },
  error: { marginTop: 8, paddingHorizontal: 24, fontFamily: fonts.regular, fontSize: 14, lineHeight: 20, color: colors.error },
  row: { minHeight: 52, paddingHorizontal: 24, justifyContent: 'center' },
  disabled: { opacity: 0.5 },
  label: { fontFamily: fonts.regular, fontSize: 16, lineHeight: 24, color: colors.ink },
  destructive: { color: colors.error },
});

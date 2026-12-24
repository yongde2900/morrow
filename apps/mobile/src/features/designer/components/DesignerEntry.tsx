import { Pressable, StyleSheet, Text, View } from 'react-native';

import type { DesignerApplication } from '@/api/gen/models';
import { colors, fonts } from '@/ui/theme';

type Props = {
  isDesigner: boolean;
  application: DesignerApplication | null | undefined; // undefined：還不知道
  onApply: () => void;
  onOpenStatus: () => void;
  onOpenProfile: () => void;
  onUpload: () => void;
};

// DesignerEntry 是「我的」頁的設計師入口，依申請狀態顯示不同文字。
export function DesignerEntry({ isDesigner, application, onApply, onOpenStatus, onOpenProfile, onUpload }: Props) {
  // approved 但 isDesigner 還是 false：/v1/me 尚未重新取得。
  if (isDesigner || application?.status === 'approved') {
    return (
      <View style={styles.row}>
        <Pressable accessibilityRole="button" style={styles.button} onPress={onOpenProfile}>
          <Text style={styles.text}>我的設計師頁</Text>
        </Pressable>
        <Pressable accessibilityRole="button" style={styles.button} onPress={onUpload}>
          <Text style={styles.text}>上傳作品</Text>
        </Pressable>
      </View>
    );
  }
  // 不知道有沒有申請時不顯示，避免讓審核中的人看到「申請成為設計師」。
  if (application === undefined) {
    return null;
  }

  const label = application === null ? '申請成為設計師' : application.status === 'pending' ? '設計師申請審核中' : '申請未通過，查看原因';

  return (
    <Pressable accessibilityRole="button" style={styles.button} onPress={application === null ? onApply : onOpenStatus}>
      <Text style={styles.text}>{label}</Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: 'row', gap: 12 },
  button: { borderWidth: 1, borderColor: colors.accent, borderRadius: 8, paddingVertical: 10, paddingHorizontal: 24 },
  text: { fontFamily: fonts.regular, fontSize: 16, color: colors.ink },
});

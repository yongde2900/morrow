import { StyleSheet, View } from 'react-native';

import type { DesignerApplication } from '@/api/gen/models';
import { ListRow } from '@/ui/ListRow';
import { colors } from '@/ui/theme';

type Props = {
  isDesigner: boolean;
  application: DesignerApplication | null | undefined; // undefined：還不知道
  onApply: () => void;
  onOpenStatus: () => void;
  onOpenProfile: () => void;
  onUpload: () => void;
};

// DesignerEntry 是「我的」頁的設計師入口，依申請狀態顯示不同的列。
export function DesignerEntry({ isDesigner, application, onApply, onOpenStatus, onOpenProfile, onUpload }: Props) {
  // approved 但 isDesigner 還是 false：/v1/me 尚未重新取得。
  if (isDesigner || application?.status === 'approved') {
    return (
      <View style={styles.card}>
        <ListRow label="我的設計師頁" onPress={onOpenProfile} />
        <View style={styles.divider} />
        <ListRow label="上傳作品" onPress={onUpload} />
      </View>
    );
  }
  // 不知道有沒有申請時不顯示，避免讓審核中的人看到「申請成為設計師」。
  if (application === undefined) {
    return null;
  }

  const label = application === null ? '申請成為設計師' : application.status === 'pending' ? '設計師申請審核中' : '申請未通過，查看原因';

  return (
    <View style={styles.card}>
      <ListRow label={label} onPress={application === null ? onApply : onOpenStatus} />
    </View>
  );
}

const styles = StyleSheet.create({
  card: { marginHorizontal: 24, borderRadius: 16, overflow: 'hidden', borderWidth: 1, borderColor: colors.border },
  divider: { height: StyleSheet.hairlineWidth, backgroundColor: colors.divider, marginLeft: 16 },
});

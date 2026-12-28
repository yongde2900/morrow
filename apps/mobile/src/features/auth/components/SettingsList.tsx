import { StyleSheet, Text, View } from 'react-native';

import type { User } from '@/api/gen/models';
import { ListRow } from '@/ui/ListRow';
import { colors, fonts } from '@/ui/theme';

type Props = {
  user: User | undefined;
  version: string | undefined;
  onEditNickname: () => void;
  onSignOut: () => void;
  onDeleteAccount: () => void;
};

// SettingsList 是設定頁的內容：帳號、登出、刪除帳號和版本號。
export function SettingsList({ user, version, onEditNickname, onSignOut, onDeleteAccount }: Props) {
  return (
    <View style={styles.container}>
      <Text style={styles.section}>帳號</Text>
      <View style={styles.card}>
        <ListRow label="暱稱" value={user?.nickname} onPress={onEditNickname} />
        <View style={styles.divider} />
        <ListRow label="Email" value={user?.email} />
      </View>
      <View style={styles.card}>
        <ListRow label="登出" onPress={onSignOut} />
      </View>
      <View style={styles.card}>
        <ListRow label="刪除帳號" destructive onPress={onDeleteAccount} />
      </View>
      {version ? <Text style={styles.version}>{`版本 ${version}`}</Text> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  container: { paddingHorizontal: 24, gap: 16 },
  section: { fontFamily: fonts.medium, fontSize: 13, lineHeight: 18, color: colors.muted, marginBottom: -8 },
  card: { borderRadius: 16, overflow: 'hidden', borderWidth: 1, borderColor: colors.border },
  divider: { height: StyleSheet.hairlineWidth, backgroundColor: colors.divider, marginLeft: 16 },
  version: { fontFamily: fonts.regular, fontSize: 12, lineHeight: 16, color: colors.muted, textAlign: 'center', marginTop: 8 },
});

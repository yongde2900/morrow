import { Alert, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { formatDate, requestDateOf } from '@/lib/date';
import { Logo } from '@/ui/Logo';
import { colors, fonts } from '@/ui/theme';

import { authErrorMessage } from '../errors';
import { useCancelAccountDeletion } from '../hooks/useAuthActions';
import { usePendingDeletion } from '../pendingDeletion';

type Props = {
  scheduledAt: string;
  onCancelled: () => void;
  onKeep: () => void;
};

// PendingDeletionNotice 是畫布 M7：登入刪除中的帳號時，選擇取消刪除或維持刪除。
export function PendingDeletionNotice({ scheduledAt, onCancelled, onKeep }: Props) {
  const insets = useSafeAreaInsets();
  const cancelToken = usePendingDeletion((s) => s.pending?.cancelToken);
  const clear = usePendingDeletion((s) => s.clear);
  const { mutateAsync, isPending, error } = useCancelAccountDeletion();
  const deleteDate = formatDate(scheduledAt);
  // 憑證失效用對話框告知後離開，不在畫面上顯示。
  const expired = error?.code === 'INVALID_CANCEL_TOKEN';

  const keep = () => {
    onKeep();
    clear();
  };

  const cancelDeletion = () => {
    if (isPending || !cancelToken) {
      return;
    }
    // 不用 mutate 的 callback：存 token 後保護路由可能先卸載這個畫面，callback 就不會被呼叫。
    mutateAsync({ data: { cancelToken } }).then(onCancelled, (cause: unknown) => {
      if ((cause as { code?: string }).code === 'INVALID_CANCEL_TOKEN') {
        Alert.alert(authErrorMessage(cause), undefined, [{ text: '好', onPress: keep }]);
      }
    });
  };

  return (
    <View style={[styles.screen, { paddingTop: insets.top }]}>
      <ScrollView style={styles.fill} contentContainerStyle={styles.content} alwaysBounceVertical={false}>
        <View style={styles.header}>
          <Logo />
        </View>
        <Text style={styles.title}>{`你的帳號將在\n${deleteDate} 刪除`}</Text>
        <Text style={styles.description}>{`你在 ${requestDateOf(scheduledAt)} 申請刪除帳號。取消刪除後，帳號會恢復正常，可以繼續使用。`}</Text>
        <View style={styles.card}>
          <Text style={styles.cardText}>{`選擇維持刪除，帳號會在 ${deleteDate} 永久刪除，無法復原。`}</Text>
        </View>
      </ScrollView>
      <View style={[styles.bottom, { paddingBottom: insets.bottom + 32 }]}>
        {error && !expired ? (
          <Text accessibilityRole="alert" style={styles.error}>
            {authErrorMessage(error)}
          </Text>
        ) : null}
        <Pressable
          accessibilityRole="button"
          accessibilityState={{ disabled: isPending }}
          disabled={isPending}
          style={[styles.button, isPending && styles.buttonDisabled]}
          onPress={cancelDeletion}>
          <Text style={styles.buttonText}>取消刪除並登入</Text>
        </Pressable>
        <Pressable
          accessibilityRole="button"
          accessibilityState={{ disabled: isPending }}
          disabled={isPending}
          style={styles.secondary}
          onPress={keep}>
          <Text style={styles.secondaryText}>維持刪除</Text>
        </Pressable>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.ground },
  fill: { flex: 1 },
  content: { paddingTop: 72, paddingHorizontal: 24, paddingBottom: 16 },
  header: { alignItems: 'flex-start' },
  title: { fontFamily: fonts.bold, fontSize: 28, lineHeight: 38, color: colors.ink, marginTop: 40 },
  description: { fontFamily: fonts.regular, fontSize: 15, lineHeight: 22, color: colors.muted, marginTop: 8 },
  card: { marginTop: 24, padding: 16, borderRadius: 16, borderWidth: 1, borderColor: colors.border, backgroundColor: colors.surface },
  cardText: { fontFamily: fonts.regular, fontSize: 14, lineHeight: 22, color: colors.ink },
  error: { fontFamily: fonts.regular, fontSize: 14, lineHeight: 20, color: colors.error },
  bottom: { paddingHorizontal: 24, gap: 8 },
  button: { height: 52, borderRadius: 26, backgroundColor: colors.accent, alignItems: 'center', justifyContent: 'center' },
  buttonDisabled: { opacity: 0.5 },
  buttonText: { fontFamily: fonts.bold, fontSize: 16, color: colors.onAccent },
  secondary: { height: 44, alignItems: 'center', justifyContent: 'center' },
  secondaryText: { fontFamily: fonts.regular, fontSize: 14, color: colors.muted },
});

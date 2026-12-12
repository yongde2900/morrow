import { useEffect, useRef, useState, type ReactNode } from 'react';
import { Keyboard, KeyboardAvoidingView, Platform, Pressable, ScrollView, StyleSheet, Text, TextInput, View, type ScrollViewInstance } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { colors, fonts } from '@/ui/theme';

import { authErrorMessage } from '../errors';
import { useRequestAccountDeletion } from '../hooks/useAuthActions';

type Props = {
  header?: ReactNode; // 標題上方：頁面放返回鍵
  onDeleted: () => void;
  onCancel: () => void;
};

const deletedItems = [
  '帳號和登入資料',
  '個人資料和風格偏好',
  '設計師資料和身分審核紀錄',
  '作品集：上傳的影片和照片',
  '你發表的留言',
  '按讚、收藏和追蹤的紀錄',
];

// DeleteAccountForm 是畫布 M6：說明會刪掉什麼，輸入密碼後申請刪除帳號。
export function DeleteAccountForm({ header, onDeleted, onCancel }: Props) {
  const [password, setPassword] = useState('');
  const [keyboardVisible, setKeyboardVisible] = useState(false);
  const scrollRef = useRef<ScrollViewInstance>(null);
  const insets = useSafeAreaInsets();
  const { mutateAsync, isPending, error } = useRequestAccountDeletion();

  const submit = () => {
    if (isPending || password === '') {
      return;
    }
    // 不用 mutate 的 callback：清掉 token 後保護路由可能先卸載這個畫面，callback 就不會被呼叫。
    // 失敗由 error 顯示。
    mutateAsync({ data: { password } }).then(onDeleted, () => {});
  };

  // 鍵盤行為和 AuthForm 相同：鍵盤開著時捲到底，內容放得下時 scrollToEnd 不會移動。
  const scrollToEnd = (animated: boolean) => scrollRef.current?.scrollToEnd({ animated });

  useEffect(() => {
    const subscriptions = [
      Keyboard.addListener('keyboardWillShow', () => setKeyboardVisible(true)),
      Keyboard.addListener('keyboardWillHide', () => setKeyboardVisible(false)),
      // 等鍵盤動畫結束、ScrollView 高度定下來之後才捲，否則會用舊的高度計算。
      Keyboard.addListener('keyboardDidShow', () => scrollToEnd(true)),
    ];
    return () => subscriptions.forEach((subscription) => subscription.remove());
  }, []);

  return (
    <KeyboardAvoidingView style={styles.screen} behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
      {/* accessible={false}：不要把整個畫面合併成一個無障礙元素。 */}
      <Pressable accessible={false} style={[styles.fill, { paddingTop: insets.top }]} onPress={() => Keyboard.dismiss()}>
        <ScrollView
          ref={scrollRef}
          style={styles.fill}
          contentContainerStyle={styles.content}
          keyboardShouldPersistTaps="handled"
          alwaysBounceVertical={false}
          onContentSizeChange={() => {
            if (keyboardVisible) {
              scrollToEnd(false);
            }
          }}>
          {header ? <View style={styles.header}>{header}</View> : null}
          <Text style={styles.title}>刪除帳號</Text>
          <Text style={styles.description}>送出後會立刻登出所有裝置。帳號會保留 14 天，這段期間重新登入就能取消刪除。</Text>
          <View style={styles.card}>
            <Text style={styles.cardTitle}>14 天後會永久刪除，無法復原</Text>
            <View style={styles.list}>
              {deletedItems.map((item) => (
                <View key={item} style={styles.item}>
                  <Text style={styles.bullet}>•</Text>
                  <Text style={styles.itemText}>{item}</Text>
                </View>
              ))}
            </View>
            <Text style={styles.cardNote}>刪除完成前，這個 email 不能用來註冊新帳號。</Text>
          </View>
          <View style={styles.field}>
            <Text style={styles.label}>輸入密碼確認</Text>
            <TextInput
              accessibilityLabel="輸入密碼確認"
              style={[styles.input, error ? styles.inputError : null]}
              secureTextEntry
              autoComplete="current-password"
              textContentType="password"
              returnKeyType="go"
              value={password}
              onChangeText={setPassword}
              onSubmitEditing={submit}
            />
            {error ? (
              <Text accessibilityRole="alert" style={styles.error}>
                {authErrorMessage(error)}
              </Text>
            ) : null}
          </View>
        </ScrollView>
        {/* 鍵盤蓋住 home indicator 時，不用再留下方安全區域。 */}
        <View style={[styles.bottom, { paddingBottom: keyboardVisible ? 32 : insets.bottom + 32 }]}>
          <Pressable
            accessibilityRole="button"
            accessibilityState={{ disabled: isPending }}
            disabled={isPending}
            style={[styles.button, isPending && styles.buttonDisabled]}
            onPress={submit}>
            <Text style={styles.buttonText}>刪除帳號</Text>
          </Pressable>
          <Pressable
            accessibilityRole="button"
            accessibilityState={{ disabled: isPending }}
            disabled={isPending}
            style={styles.secondary}
            onPress={onCancel}>
            <Text style={styles.secondaryText}>取消</Text>
          </Pressable>
        </View>
      </Pressable>
    </KeyboardAvoidingView>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.ground },
  fill: { flex: 1 },
  content: { paddingTop: 16, paddingHorizontal: 24, paddingBottom: 16 },
  header: { alignItems: 'flex-start' },
  title: { fontFamily: fonts.bold, fontSize: 26, lineHeight: 36, color: colors.ink, marginTop: 12 },
  description: { fontFamily: fonts.regular, fontSize: 14, lineHeight: 22, color: colors.muted, marginTop: 8 },
  card: { marginTop: 24, padding: 16, borderRadius: 16, borderWidth: 1, borderColor: colors.border, backgroundColor: colors.surface, gap: 10 },
  cardTitle: { fontFamily: fonts.bold, fontSize: 14, lineHeight: 20, color: colors.ink },
  list: { gap: 6 },
  item: { flexDirection: 'row' },
  bullet: { width: 20, paddingLeft: 6, fontFamily: fonts.regular, fontSize: 14, lineHeight: 20, color: colors.ink },
  itemText: { flex: 1, fontFamily: fonts.regular, fontSize: 14, lineHeight: 20, color: colors.ink },
  cardNote: { fontFamily: fonts.regular, fontSize: 13, lineHeight: 20, color: colors.muted },
  field: { marginTop: 24, gap: 6 },
  label: { fontFamily: fonts.medium, fontSize: 13, lineHeight: 18, color: colors.ink },
  input: {
    height: 48,
    borderRadius: 12,
    paddingHorizontal: 14,
    paddingVertical: 0,
    borderWidth: 1,
    borderColor: colors.border,
    backgroundColor: colors.surface,
    fontFamily: fonts.regular,
    fontSize: 16,
    color: colors.ink,
  },
  inputError: { borderColor: colors.error },
  error: { marginTop: 4, fontFamily: fonts.regular, fontSize: 14, lineHeight: 20, color: colors.error },
  bottom: { paddingHorizontal: 24, gap: 8 },
  // 畫布上刪除按鈕是 #B4234F，和錯誤文字同一個 token。
  button: { height: 52, borderRadius: 26, backgroundColor: colors.error, alignItems: 'center', justifyContent: 'center' },
  buttonDisabled: { opacity: 0.5 },
  buttonText: { fontFamily: fonts.bold, fontSize: 16, color: colors.onAccent },
  secondary: { height: 44, alignItems: 'center', justifyContent: 'center' },
  secondaryText: { fontFamily: fonts.regular, fontSize: 14, color: colors.muted },
});

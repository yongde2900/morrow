import { isValidElement, useEffect, useRef, useState, type ReactNode } from 'react';
import { Keyboard, KeyboardAvoidingView, Platform, Pressable, ScrollView, StyleSheet, Text, TextInput, View, type ScrollViewInstance, type TextInputInstance } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { Logo } from '@/ui/Logo';
import { colors, fonts } from '@/ui/theme';

type Props = {
  header?: ReactNode; // 標題上方：登入頁放 <Logo />，註冊頁放返回鍵
  title: string;
  subtitle: string;
  submitLabel: string;
  pending: boolean;
  error?: string;
  passwordHint?: string; // 密碼欄下方的提示（註冊頁用）
  passwordAutoComplete?: 'current-password' | 'new-password';
  onSubmit: (email: string, password: string) => void;
  footer?: ReactNode; // 送出按鈕下方的連結
};

// AuthForm 是登入和註冊共用的表單，只負責畫面和輸入，不呼叫 API。
export function AuthForm({
  header,
  title,
  subtitle,
  submitLabel,
  pending,
  error,
  passwordHint,
  passwordAutoComplete = 'current-password',
  onSubmit,
  footer,
}: Props) {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const passwordRef = useRef<TextInputInstance>(null);
  const scrollRef = useRef<ScrollViewInstance>(null);
  const insets = useSafeAreaInsets();
  // 畫布上 Logo 和返回鍵的上下間距不同。
  const hasLogo = isValidElement(header) && header.type === Logo;
  const inputStyle = [styles.input, error ? styles.inputError : null];

  const submit = () => {
    if (!pending) {
      onSubmit(email.trim(), password);
    }
  };

  const [keyboardVisible, setKeyboardVisible] = useState(false);

  // 鍵盤開著時，小螢幕放不下整張表單；捲到底讓密碼欄、提示和錯誤訊息留在按鈕上方。
  // 內容放得下時 scrollToEnd 不會移動。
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
      {/* 上方安全區域留在捲動區外面，內容才不會捲進狀態列。 */}
      <Pressable testID="auth-form-background" accessible={false} style={[styles.fill, { paddingTop: insets.top }]} onPress={() => Keyboard.dismiss()}>
        <ScrollView
          ref={scrollRef}
          testID="auth-form-scroll"
          style={styles.fill}
          contentContainerStyle={[styles.content, { paddingTop: hasLogo ? 72 : 16 }]}
          keyboardShouldPersistTaps="handled"
          alwaysBounceVertical={false}
          onContentSizeChange={() => {
            if (keyboardVisible) {
              scrollToEnd(false);
            }
          }}>
          {header ? <View style={styles.header}>{header}</View> : null}
          <Text style={[styles.title, { marginTop: hasLogo ? 40 : 24 }]}>{title}</Text>
          <Text style={styles.subtitle}>{subtitle}</Text>
          <View style={styles.form}>
            <View style={styles.field}>
              <Text style={styles.label}>Email</Text>
              <TextInput
                accessibilityLabel="Email"
                style={inputStyle}
                placeholder="you@example.com"
                placeholderTextColor={colors.muted}
                autoCapitalize="none"
                autoComplete="email"
                textContentType="emailAddress"
                keyboardType="email-address"
                returnKeyType="next"
                submitBehavior="submit"
                value={email}
                onChangeText={setEmail}
                onSubmitEditing={() => passwordRef.current?.focus()}
              />
            </View>
            <View style={styles.field}>
              <Text style={styles.label}>密碼</Text>
              <TextInput
                ref={passwordRef}
                accessibilityLabel="密碼"
                style={inputStyle}
                secureTextEntry
                autoComplete={passwordAutoComplete}
                textContentType={passwordAutoComplete === 'new-password' ? 'newPassword' : 'password'}
                returnKeyType="go"
                value={password}
                onChangeText={setPassword}
                onSubmitEditing={submit}
              />
              {passwordHint ? <Text style={styles.hint}>{passwordHint}</Text> : null}
            </View>
            {error ? (
              <Text accessibilityRole="alert" style={styles.error}>
                {error}
              </Text>
            ) : null}
          </View>
        </ScrollView>
        {/* 鍵盤蓋住 home indicator 時，不用再留下方安全區域。 */}
        <View testID="auth-form-bottom" style={[styles.bottom, { paddingBottom: keyboardVisible ? 32 : insets.bottom + 32 }]}>
          <Pressable
            accessibilityRole="button"
            accessibilityState={{ disabled: pending }}
            disabled={pending}
            style={[styles.button, pending && styles.buttonDisabled]}
            onPress={submit}>
            <Text style={styles.buttonText}>{submitLabel}</Text>
          </Pressable>
          {footer}
        </View>
      </Pressable>
    </KeyboardAvoidingView>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.ground },
  fill: { flex: 1 },
  content: { paddingHorizontal: 24, paddingBottom: 16 },
  header: { alignItems: 'flex-start' },
  title: { fontFamily: fonts.bold, fontSize: 28, lineHeight: 38, color: colors.ink },
  subtitle: { fontFamily: fonts.regular, fontSize: 15, lineHeight: 22, color: colors.muted, marginTop: 8 },
  form: { marginTop: 32, gap: 16 },
  field: { gap: 6 },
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
  hint: { fontFamily: fonts.regular, fontSize: 12, lineHeight: 16, color: colors.muted },
  error: { fontFamily: fonts.regular, fontSize: 14, lineHeight: 20, color: colors.error },
  bottom: { paddingHorizontal: 24, gap: 8 },
  button: { height: 52, borderRadius: 26, backgroundColor: colors.accent, alignItems: 'center', justifyContent: 'center' },
  buttonDisabled: { opacity: 0.5 },
  buttonText: { fontFamily: fonts.bold, fontSize: 16, color: colors.onAccent },
});

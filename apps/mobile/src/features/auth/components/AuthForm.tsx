import { isValidElement, useRef, useState, type ReactNode } from 'react';
import { Keyboard, KeyboardAvoidingView, Platform, Pressable, ScrollView, StyleSheet, Text, TextInput, View, type TextInputInstance } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { validateNickname } from '../nickname';
import { Logo } from '@/ui/Logo';
import { colors, fonts } from '@/ui/theme';
import { useKeyboardAwareScroll } from '@/ui/useKeyboardAwareScroll';

type Props = {
  header?: ReactNode; // 標題上方：登入頁放 <Logo />，註冊頁放返回鍵
  title: string;
  subtitle: string;
  submitLabel: string;
  pending: boolean;
  error?: string;
  passwordHint?: string; // 密碼欄下方的提示（註冊頁用）
  passwordAutoComplete?: 'current-password' | 'new-password';
  withNickname?: boolean; // 註冊頁：email 上方多一個必填的暱稱欄位
  onSubmit: (email: string, password: string, nickname?: string) => void;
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
  withNickname,
  onSubmit,
  footer,
}: Props) {
  const [nickname, setNickname] = useState('');
  const [nicknameError, setNicknameError] = useState<string>();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const emailRef = useRef<TextInputInstance>(null);
  const passwordRef = useRef<TextInputInstance>(null);
  const insets = useSafeAreaInsets();
  const { scrollRef, bottomPadding, onContentSizeChange } = useKeyboardAwareScroll();
  // 畫布上 Logo 和返回鍵的上下間距不同。
  const hasLogo = isValidElement(header) && header.type === Logo;
  const inputStyle = [styles.input, error ? styles.inputError : null];

  const submit = () => {
    if (pending) {
      return;
    }
    if (!withNickname) {
      onSubmit(email.trim(), password);
      return;
    }
    const nicknameProblem = validateNickname(nickname);
    setNicknameError(nicknameProblem);
    if (!nicknameProblem) {
      onSubmit(email.trim(), password, nickname.trim());
    }
  };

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
          onContentSizeChange={onContentSizeChange}>
          {header ? <View style={styles.header}>{header}</View> : null}
          <Text style={[styles.title, { marginTop: hasLogo ? 40 : 24 }]}>{title}</Text>
          <Text style={styles.subtitle}>{subtitle}</Text>
          <View style={styles.form}>
            {withNickname ? (
              <View style={styles.field}>
                <Text style={styles.label}>暱稱</Text>
                <TextInput
                  accessibilityLabel="暱稱"
                  style={[styles.input, nicknameError ? styles.inputError : null]}
                  placeholder="大家會看到的名字"
                  placeholderTextColor={colors.muted}
                  textContentType="nickname"
                  returnKeyType="next"
                  submitBehavior="submit"
                  value={nickname}
                  onChangeText={setNickname}
                  onSubmitEditing={() => emailRef.current?.focus()}
                />
                {nicknameError ? (
                  <Text accessibilityRole="alert" style={styles.error}>
                    {nicknameError}
                  </Text>
                ) : (
                  <Text style={styles.hint}>1 到 30 個字</Text>
                )}
              </View>
            ) : null}
            <View style={styles.field}>
              <Text style={styles.label}>Email</Text>
              <TextInput
                ref={emailRef}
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
        <View testID="auth-form-bottom" style={[styles.bottom, { paddingBottom: bottomPadding }]}>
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

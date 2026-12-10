import { useState, type ReactNode } from 'react';
import { Pressable, StyleSheet, Text, TextInput, View } from 'react-native';

import { colors } from '@/ui/theme';

type Props = {
  title: string;
  submitLabel: string;
  pending: boolean;
  error?: string;
  onSubmit: (email: string, password: string) => void;
  footer?: ReactNode;
  passwordAutoComplete?: 'current-password' | 'new-password';
};

// AuthForm 是登入和註冊共用的表單，只負責畫面和輸入，不呼叫 API。
export function AuthForm({ title, submitLabel, pending, error, onSubmit, footer, passwordAutoComplete = 'current-password' }: Props) {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');

  const submit = () => {
    if (!pending) {
      onSubmit(email.trim(), password);
    }
  };

  return (
    <View style={styles.container}>
      <Text style={styles.title}>{title}</Text>
      <TextInput
        accessibilityLabel="Email"
        style={styles.input}
        placeholder="Email"
        autoCapitalize="none"
        autoComplete="email"
        textContentType="emailAddress"
        returnKeyType="next"
        keyboardType="email-address"
        value={email}
        onChangeText={setEmail}
      />
      <TextInput
        accessibilityLabel="密碼"
        style={styles.input}
        placeholder="密碼（8 到 128 個字元）"
        secureTextEntry
        autoComplete={passwordAutoComplete}
        textContentType={passwordAutoComplete === 'new-password' ? 'newPassword' : 'password'}
        returnKeyType="go"
        value={password}
        onChangeText={setPassword}
        onSubmitEditing={submit}
      />
      {error ? <Text style={styles.error}>{error}</Text> : null}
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
  );
}

const styles = StyleSheet.create({
  container: { flex: 1, justifyContent: 'center', gap: 12, padding: 24, backgroundColor: colors.ground },
  title: { fontSize: 28, color: colors.ink, marginBottom: 8 },
  input: { borderWidth: 1, borderColor: colors.border, borderRadius: 8, padding: 12, fontSize: 16, backgroundColor: colors.surface },
  error: { color: colors.error },
  button: { backgroundColor: colors.accent, borderRadius: 8, padding: 14, alignItems: 'center' },
  buttonDisabled: { opacity: 0.5 },
  buttonText: { color: colors.onAccent, fontSize: 16 },
});

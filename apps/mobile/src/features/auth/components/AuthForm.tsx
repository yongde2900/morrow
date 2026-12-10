import { useState, type ReactNode } from 'react';
import { Pressable, StyleSheet, Text, TextInput, View } from 'react-native';

type Props = {
  title: string;
  submitLabel: string;
  pending: boolean;
  error?: string;
  onSubmit: (email: string, password: string) => void;
  footer?: ReactNode;
};

// AuthForm 是登入和註冊共用的表單，只負責畫面和輸入，不呼叫 API。
export function AuthForm({ title, submitLabel, pending, error, onSubmit, footer }: Props) {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');

  return (
    <View style={styles.container}>
      <Text style={styles.title}>{title}</Text>
      <TextInput
        accessibilityLabel="Email"
        style={styles.input}
        placeholder="Email"
        autoCapitalize="none"
        autoComplete="email"
        keyboardType="email-address"
        value={email}
        onChangeText={setEmail}
      />
      <TextInput
        accessibilityLabel="密碼"
        style={styles.input}
        placeholder="密碼（8 到 128 個字元）"
        secureTextEntry
        value={password}
        onChangeText={setPassword}
      />
      {error ? <Text style={styles.error}>{error}</Text> : null}
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ disabled: pending }}
        disabled={pending}
        style={[styles.button, pending && styles.buttonDisabled]}
        onPress={() => onSubmit(email.trim(), password)}>
        <Text style={styles.buttonText}>{submitLabel}</Text>
      </Pressable>
      {footer}
    </View>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1, justifyContent: 'center', gap: 12, padding: 24, backgroundColor: '#FFF7F8' },
  title: { fontSize: 28, color: '#2B1B24', marginBottom: 8 },
  input: { borderWidth: 1, borderColor: '#EBD5DD', borderRadius: 8, padding: 12, fontSize: 16, backgroundColor: '#fff' },
  error: { color: '#D6336C' },
  button: { backgroundColor: '#D6336C', borderRadius: 8, padding: 14, alignItems: 'center' },
  buttonDisabled: { opacity: 0.5 },
  buttonText: { color: '#fff', fontSize: 16 },
});

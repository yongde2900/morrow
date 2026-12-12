import type { ReactNode, Ref } from 'react';
import { StyleSheet, Text, TextInput, View, type TextInputInstance, type TextInputProps } from 'react-native';

import { colors, fonts } from './theme';

type Props = TextInputProps & { label: string; error?: string; ref?: Ref<TextInputInstance> };

// FormField 是表單的一欄：標籤、輸入框和下方的錯誤訊息。
export function FormField({ label, error, ref, ...props }: Props) {
  return (
    <View style={styles.field}>
      <Text style={styles.label}>{label}</Text>
      <TextInput
        ref={ref}
        accessibilityLabel={label}
        style={[styles.input, error ? styles.inputError : null]}
        placeholderTextColor={colors.muted}
        {...props}
      />
      <ErrorText>{error}</ErrorText>
    </View>
  );
}

// ErrorText 沒有內容時不顯示。alert：整個表單的錯誤，讓螢幕閱讀器念出來。
export function ErrorText({ children, alert }: { children?: ReactNode; alert?: boolean }) {
  return children ? (
    <Text accessibilityRole={alert ? 'alert' : undefined} style={styles.error}>
      {children}
    </Text>
  ) : null;
}

const styles = StyleSheet.create({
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
  error: { fontFamily: fonts.regular, fontSize: 14, lineHeight: 20, color: colors.error },
});

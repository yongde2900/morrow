import { type ReactNode, type Ref, useRef, useState } from 'react';
import { Keyboard, KeyboardAvoidingView, Platform, Pressable, ScrollView, StyleSheet, Text, TextInput, View, type TextInputInstance, type TextInputProps } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { ApiError } from '@/api/fetcher';
import type { DesignerContact } from '@/api/gen/models';
import { colors, fonts } from '@/ui/theme';
import { useKeyboardAwareScroll } from '@/ui/useKeyboardAwareScroll';

import { designerErrorMessage } from '../errors';
import { useUpdateContact } from '../hooks/useUpdateContact';
import { validateContact, type FieldErrors } from '../validation';

type Props = {
  header?: ReactNode; // 標題上方：頁面放返回鍵
  initial: DesignerContact;
  onSaved: () => void;
};

// 後端的欄位錯誤要顯示在哪一欄。
const errorFields: Record<string, keyof DesignerContact> = {
  INVALID_LINE_ID: 'lineId',
  INVALID_INSTAGRAM: 'instagram',
  INVALID_PHONE: 'phone',
  INVALID_BOOKING_URL: 'bookingUrl',
};

// ContactForm 是編輯聯繫方式（M9）。
export function ContactForm({ header, initial, onSaved }: Props) {
  const [values, setValues] = useState({
    lineId: initial.lineId ?? '',
    instagram: initial.instagram ?? '',
    phone: initial.phone ?? '',
    bookingUrl: initial.bookingUrl ?? '',
  });
  const [localErrors, setLocalErrors] = useState<FieldErrors>({});
  const instagramRef = useRef<TextInputInstance>(null);
  const phoneRef = useRef<TextInputInstance>(null);
  const insets = useSafeAreaInsets();
  const { scrollRef, bottomPadding, onContentSizeChange } = useKeyboardAwareScroll();
  const save = useUpdateContact();

  const serverField = save.error instanceof ApiError ? errorFields[save.error.code] : undefined;
  const fieldErrors: FieldErrors = serverField ? { [serverField]: designerErrorMessage(save.error) } : localErrors;

  const submit = () => {
    if (save.isPending) {
      return;
    }
    const errors = validateContact(values);
    setLocalErrors(errors);
    save.reset();
    if (Object.keys(errors).length === 0) {
      save.mutate({ data: values }, { onSuccess: onSaved });
    }
  };

  const bind = (name: keyof DesignerContact) => ({
    value: values[name],
    error: fieldErrors[name],
    onChangeText: (value: string) => setValues((current) => ({ ...current, [name]: value })),
  });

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
          onContentSizeChange={onContentSizeChange}>
          {header ? <View style={styles.header}>{header}</View> : null}
          <Text style={styles.title}>聯繫方式</Text>
          <Text style={styles.description}>顧客會在你的設計師頁看到這些聯繫方式，沒填的不會顯示。</Text>
          <View style={styles.form}>
            <Field
              {...bind('lineId')}
              label="LINE ID"
              returnKeyType="next"
              submitBehavior="submit"
              onSubmitEditing={() => instagramRef.current?.focus()}
            />
            <Field
              {...bind('instagram')}
              ref={instagramRef}
              label="Instagram 帳號"
              returnKeyType="next"
              submitBehavior="submit"
              onSubmitEditing={() => phoneRef.current?.focus()}
            />
            {/* phone-pad 沒有換行鍵，接下一欄要用點的。 */}
            <Field
              {...bind('phone')}
              ref={phoneRef}
              label="電話"
              placeholder="例如 0912345678 或 02-23456789"
              keyboardType="phone-pad"
              textContentType="telephoneNumber"
              autoComplete="tel"
            />
            <Field
              {...bind('bookingUrl')}
              label="外部預約連結"
              placeholder="https://"
              keyboardType="url"
              textContentType="URL"
              returnKeyType="done"
              onSubmitEditing={submit}
            />
          </View>
        </ScrollView>
        <View style={[styles.bottom, { paddingBottom: bottomPadding }]}>
          {save.error && !serverField ? (
            <Text accessibilityRole="alert" style={styles.error}>
              {designerErrorMessage(save.error)}
            </Text>
          ) : null}
          <Pressable
            accessibilityRole="button"
            accessibilityState={{ disabled: save.isPending }}
            disabled={save.isPending}
            style={[styles.button, save.isPending && styles.buttonDisabled]}
            onPress={submit}>
            <Text style={styles.buttonText}>儲存</Text>
          </Pressable>
        </View>
      </Pressable>
    </KeyboardAvoidingView>
  );
}

function Field({ label, error, ref, ...props }: TextInputProps & { label: string; error?: string; ref?: Ref<TextInputInstance> }) {
  return (
    <View style={styles.field}>
      <Text style={styles.label}>{label}</Text>
      <TextInput
        ref={ref}
        accessibilityLabel={label}
        style={[styles.input, error ? styles.inputError : null]}
        placeholderTextColor={colors.muted}
        autoCapitalize="none"
        autoCorrect={false}
        {...props}
      />
      {error ? <Text style={styles.error}>{error}</Text> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.ground },
  fill: { flex: 1 },
  content: { paddingTop: 16, paddingHorizontal: 24, paddingBottom: 16 },
  header: { alignItems: 'flex-start' },
  title: { fontFamily: fonts.bold, fontSize: 26, lineHeight: 36, color: colors.ink, marginTop: 12 },
  description: { fontFamily: fonts.regular, fontSize: 14, lineHeight: 22, color: colors.muted, marginTop: 8 },
  form: { marginTop: 24, gap: 16 },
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
  bottom: { paddingHorizontal: 24, gap: 12 },
  button: { height: 52, borderRadius: 26, backgroundColor: colors.accent, alignItems: 'center', justifyContent: 'center' },
  buttonDisabled: { opacity: 0.5 },
  buttonText: { fontFamily: fonts.bold, fontSize: 16, color: colors.onAccent },
});

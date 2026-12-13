import { type ReactNode, useRef, useState } from 'react';
import { Keyboard, KeyboardAvoidingView, Platform, Pressable, ScrollView, StyleSheet, Text, View, type TextInputInstance } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { ApiError } from '@/api/fetcher';
import type { DesignerContact } from '@/api/gen/models';
import { ErrorText, FormField } from '@/ui/FormField';
import { PrimaryButton } from '@/ui/PrimaryButton';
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
    autoCapitalize: 'none' as const,
    autoCorrect: false,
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
            <FormField
              {...bind('lineId')}
              label="LINE ID"
              returnKeyType="next"
              submitBehavior="submit"
              onSubmitEditing={() => instagramRef.current?.focus()}
            />
            <FormField
              {...bind('instagram')}
              ref={instagramRef}
              label="Instagram 帳號"
              returnKeyType="next"
              submitBehavior="submit"
              onSubmitEditing={() => phoneRef.current?.focus()}
            />
            {/* phone-pad 沒有換行鍵，接下一欄要用點的。 */}
            <FormField
              {...bind('phone')}
              ref={phoneRef}
              label="電話"
              placeholder="例如 0912345678 或 02-23456789"
              keyboardType="phone-pad"
              textContentType="telephoneNumber"
              autoComplete="tel"
            />
            <FormField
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
          <ErrorText alert>{save.error && !serverField ? designerErrorMessage(save.error) : null}</ErrorText>
          <PrimaryButton label="儲存" disabled={save.isPending} onPress={submit} />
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
  form: { marginTop: 24, gap: 16 },
  bottom: { paddingHorizontal: 24, gap: 12 },
});

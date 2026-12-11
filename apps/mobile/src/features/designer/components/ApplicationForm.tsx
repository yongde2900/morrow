import { useEffect, useRef, useState, type ReactNode } from 'react';
import { Keyboard, KeyboardAvoidingView, Platform, Pressable, ScrollView, StyleSheet, Text, TextInput, View, type ScrollViewInstance, type TextInputInstance } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import type { DesignerApplicationInput, DesignerSkill } from '@/api/gen/models';
import { colors, fonts } from '@/ui/theme';

import { skillOptions } from '../skills';
import { validateApplication, type FieldErrors } from '../validation';

type Props = {
  header?: ReactNode; // 標題上方：頁面放返回鍵
  initial?: DesignerApplicationInput; // 重新申請時帶入上一次的內容
  pending: boolean;
  error?: string;
  onSubmit: (input: DesignerApplicationInput) => void;
};

// ApplicationForm 是設計師申請表，只負責畫面、輸入和欄位檢查，不呼叫 API。
export function ApplicationForm({ header, initial, pending, error, onSubmit }: Props) {
  const [displayName, setDisplayName] = useState(initial?.displayName ?? '');
  const [shopName, setShopName] = useState(initial?.shopName ?? '');
  const [instagram, setInstagram] = useState(initial?.instagram ?? '');
  const [skills, setSkills] = useState<DesignerSkill[]>(initial?.skills ?? []);
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>({});
  const [keyboardVisible, setKeyboardVisible] = useState(false);
  const shopNameRef = useRef<TextInputInstance>(null);
  const instagramRef = useRef<TextInputInstance>(null);
  const scrollRef = useRef<ScrollViewInstance>(null);
  const insets = useSafeAreaInsets();

  const submit = () => {
    if (pending) {
      return;
    }
    const input = {
      displayName,
      shopName,
      instagram,
      skills: skillOptions.map((option) => option.value).filter((value) => skills.includes(value)),
    };
    const errors = validateApplication(input);
    setFieldErrors(errors);
    if (Object.keys(errors).length === 0) {
      onSubmit(input);
    }
  };

  const toggle = (skill: DesignerSkill) =>
    setSkills((current) => (current.includes(skill) ? current.filter((value) => value !== skill) : [...current, skill]));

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

  const fieldError = (message?: string) => (message ? <Text style={styles.error}>{message}</Text> : null);
  const inputStyle = (message?: string) => [styles.input, message ? styles.inputError : null];

  return (
    <KeyboardAvoidingView style={styles.screen} behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
      {/* accessible={false}：不要把整個畫面合併成一個無障礙元素。 */}
      <Pressable testID="application-form-background" accessible={false} style={[styles.fill, { paddingTop: insets.top }]} onPress={() => Keyboard.dismiss()}>
        <ScrollView
          ref={scrollRef}
          testID="application-form-scroll"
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
          <Text style={styles.title}>申請成為設計師</Text>
          <Text style={styles.description}>審核通過後就能上傳作品。我們會在 3 個工作天內回覆。</Text>
          <View style={styles.form}>
            <View style={styles.field}>
              <Text style={styles.label}>姓名或稱呼</Text>
              <TextInput
                accessibilityLabel="姓名或稱呼"
                style={inputStyle(fieldErrors.displayName)}
                autoComplete="name"
                textContentType="name"
                returnKeyType="next"
                submitBehavior="submit"
                value={displayName}
                onChangeText={setDisplayName}
                onSubmitEditing={() => shopNameRef.current?.focus()}
              />
              {fieldError(fieldErrors.displayName)}
            </View>
            <View style={styles.field}>
              <Text style={styles.label}>任職店家</Text>
              <TextInput
                ref={shopNameRef}
                accessibilityLabel="任職店家"
                style={inputStyle(fieldErrors.shopName)}
                placeholder="店名與分店"
                placeholderTextColor={colors.muted}
                returnKeyType="next"
                submitBehavior="submit"
                value={shopName}
                onChangeText={setShopName}
                onSubmitEditing={() => instagramRef.current?.focus()}
              />
              {fieldError(fieldErrors.shopName)}
            </View>
            <View style={styles.field}>
              <Text style={styles.label}>Instagram 帳號</Text>
              <TextInput
                ref={instagramRef}
                accessibilityLabel="Instagram 帳號"
                style={inputStyle(fieldErrors.instagram)}
                placeholder="@"
                placeholderTextColor={colors.muted}
                autoCapitalize="none"
                autoCorrect={false}
                returnKeyType="go"
                value={instagram}
                onChangeText={setInstagram}
                onSubmitEditing={submit}
              />
              {fieldError(fieldErrors.instagram)}
            </View>
            <View style={styles.field}>
              <Text style={styles.label}>擅長項目</Text>
              <View style={styles.chips}>
                {skillOptions.map(({ value, label }) => {
                  const selected = skills.includes(value);
                  return (
                    <Pressable
                      key={value}
                      accessibilityRole="button"
                      accessibilityState={{ selected }}
                      style={[styles.chip, selected && styles.chipSelected]}
                      onPress={() => toggle(value)}>
                      <Text style={[styles.chipText, selected && styles.chipTextSelected]}>{label}</Text>
                    </Pressable>
                  );
                })}
              </View>
              {fieldError(fieldErrors.skills)}
            </View>
          </View>
        </ScrollView>
        {/* 鍵盤蓋住 home indicator 時，不用再留下方安全區域。 */}
        <View testID="application-form-bottom" style={[styles.bottom, { paddingBottom: keyboardVisible ? 32 : insets.bottom + 32 }]}>
          {error ? (
            <Text accessibilityRole="alert" style={styles.error}>
              {error}
            </Text>
          ) : null}
          <Text style={styles.note}>送出後，我們會透過你填的 Instagram 或店家確認身分。聯繫方式可以在審核通過後於個人頁設定。</Text>
          <Pressable
            accessibilityRole="button"
            accessibilityState={{ disabled: pending }}
            disabled={pending}
            style={[styles.button, pending && styles.buttonDisabled]}
            onPress={submit}>
            <Text style={styles.buttonText}>送出申請</Text>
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
  chips: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  chip: {
    height: 36,
    paddingHorizontal: 14,
    borderRadius: 18,
    borderWidth: 1,
    borderColor: colors.border,
    backgroundColor: colors.surface,
    justifyContent: 'center',
  },
  chipSelected: { borderColor: colors.accent, backgroundColor: colors.accent },
  chipText: { fontFamily: fonts.medium, fontSize: 13, color: colors.ink },
  chipTextSelected: { color: colors.onAccent },
  error: { fontFamily: fonts.regular, fontSize: 14, lineHeight: 20, color: colors.error },
  bottom: { paddingHorizontal: 24, gap: 12 },
  note: { fontFamily: fonts.regular, fontSize: 12, lineHeight: 18, color: colors.muted },
  button: { height: 52, borderRadius: 26, backgroundColor: colors.accent, alignItems: 'center', justifyContent: 'center' },
  buttonDisabled: { opacity: 0.5 },
  buttonText: { fontFamily: fonts.bold, fontSize: 16, color: colors.onAccent },
});

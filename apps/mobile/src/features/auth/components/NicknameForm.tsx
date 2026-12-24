import { type ReactNode, useState } from 'react';
import { Keyboard, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { ApiError } from '@/api/fetcher';
import { FormField } from '@/ui/FormField';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { colors, fonts } from '@/ui/theme';

import { useUpdateNickname } from '../hooks/useUpdateNickname';
import { nicknameError, validateNickname } from '../nickname';

type Props = { header?: ReactNode; initial: string; onSaved: () => void };

// NicknameForm 是設定頁的修改暱稱。
export function NicknameForm({ header, initial, onSaved }: Props) {
  const [nickname, setNickname] = useState(initial);
  const [localError, setLocalError] = useState<string>();
  const insets = useSafeAreaInsets();
  const save = useUpdateNickname();

  const serverError = save.error
    ? save.error instanceof ApiError && save.error.code === 'INVALID_NICKNAME'
      ? nicknameError
      : '儲存失敗，請稍後再試'
    : undefined;

  const submit = () => {
    if (save.isPending) {
      return;
    }
    const error = validateNickname(nickname);
    setLocalError(error);
    save.reset();
    if (!error) {
      save.mutate({ data: { nickname: nickname.trim() } }, { onSuccess: onSaved });
    }
  };

  return (
    <View style={styles.screen}>
      {/* accessible={false}：不要把整個畫面合併成一個無障礙元素。 */}
      <Pressable accessible={false} style={[styles.fill, { paddingTop: insets.top }]} onPress={() => Keyboard.dismiss()}>
        <ScrollView
          style={styles.fill}
          contentContainerStyle={styles.content}
          keyboardShouldPersistTaps="handled"
          keyboardDismissMode="interactive"
          alwaysBounceVertical={false}
          automaticallyAdjustKeyboardInsets>
          {header ? <View style={styles.header}>{header}</View> : null}
          <Text style={styles.title}>暱稱</Text>
          <Text style={styles.description}>1 到 30 個字，會顯示在「我的」頁。</Text>
          <View style={styles.form}>
            <FormField
              label="暱稱"
              textContentType="nickname"
              returnKeyType="done"
              value={nickname}
              error={localError ?? serverError}
              onChangeText={setNickname}
              onSubmitEditing={submit}
            />
          </View>
        </ScrollView>
        <View style={[styles.bottom, { paddingBottom: insets.bottom + 32 }]}>
          <PrimaryButton label="儲存" disabled={save.isPending} onPress={submit} />
        </View>
      </Pressable>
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
  form: { marginTop: 24 },
  bottom: { paddingHorizontal: 24, gap: 12 },
});

import { useState } from 'react';
import { Pressable, StyleSheet, Text, TextInput, View } from 'react-native';

import { colors, fonts } from '@/ui/theme';

import { useStyleTags } from '../hooks/useStyleTags';

type Props = { value: string[]; onChange: (tags: string[]) => void; disabled?: boolean };

const maxTags = 5;

// TagPicker 是風格標籤：已選的在上面，輸入框下面是建議；沒有輸入時是最常用的標籤，
// 輸入時是相符的標籤加上最後一項「新增」。
export function TagPicker({ value, onChange, disabled }: Props) {
  const [text, setText] = useState('');
  // 輸入框保留原文（改寫會干擾中文輸入法組字）；查詢和新增時才去掉 # 和空白。
  const name = text.replace(/[#\s]/g, '');
  const { data } = useStyleTags(name);
  const full = value.length >= maxTags;
  const suggestions = (data?.status === 200 ? data.data.items : []).filter((tag) => !value.includes(tag.name));
  const canAdd = name !== '' && !value.includes(name);

  const add = (name: string) => {
    onChange([...value, name]);
    setText('');
  };

  return (
    <View style={styles.container}>
      <Text style={styles.label}>風格標籤</Text>
      {value.length > 0 ? (
        <View style={styles.chips}>
          {value.map((name) => (
            <Pressable
              key={name}
              accessibilityRole="button"
              accessibilityLabel={`移除 ${name}`}
              accessibilityState={{ disabled: !!disabled }}
              disabled={disabled}
              style={styles.selected}
              onPress={() => onChange(value.filter((tag) => tag !== name))}>
              <Text style={styles.selectedText}>
                #{name} ✕
              </Text>
            </Pressable>
          ))}
        </View>
      ) : null}
      <TextInput
        accessibilityLabel="風格標籤"
        style={styles.input}
        placeholder="輸入標籤，例如：層次剪"
        placeholderTextColor={colors.muted}
        maxLength={20}
        editable={!disabled && !full}
        autoCapitalize="none"
        autoCorrect={false}
        returnKeyType="done"
        value={text}
        onChangeText={setText}
        onSubmitEditing={() => canAdd && add(name)}
      />
      <Text style={styles.count}>已選 {value.length} 個，最多 {maxTags} 個</Text>
      {full || disabled ? null : (
        <View>
          {suggestions.map((tag) => (
            <Pressable key={tag.id} accessibilityRole="button" style={styles.row} onPress={() => add(tag.name)}>
              <Text style={styles.name}>{tag.name}</Text>
              <Text style={styles.usage}>{tag.workCount} 個作品</Text>
            </Pressable>
          ))}
          {canAdd ? (
            <Pressable accessibilityRole="button" style={styles.row} onPress={() => add(name)}>
              <Text style={styles.add}>新增「{name}」</Text>
            </Pressable>
          ) : null}
        </View>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  container: { gap: 8 },
  label: { fontFamily: fonts.medium, fontSize: 13, lineHeight: 18, color: colors.ink },
  chips: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  selected: { minHeight: 36, paddingHorizontal: 14, borderRadius: 18, backgroundColor: colors.accent, justifyContent: 'center' },
  selectedText: { fontFamily: fonts.medium, fontSize: 13, color: colors.onAccent },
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
  count: { fontFamily: fonts.regular, fontSize: 12, lineHeight: 18, color: colors.muted },
  row: { minHeight: 44, flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
  name: { fontFamily: fonts.regular, fontSize: 15, color: colors.ink },
  usage: { fontFamily: fonts.regular, fontSize: 13, color: colors.muted },
  add: { fontFamily: fonts.medium, fontSize: 15, color: colors.accent },
});

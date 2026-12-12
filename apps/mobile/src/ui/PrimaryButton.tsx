import { Pressable, StyleSheet, Text } from 'react-native';

import { colors, fonts } from './theme';

type Props = { label: string; disabled: boolean; onPress: () => void };

// PrimaryButton 是表單底部的主按鈕。
export function PrimaryButton({ label, disabled, onPress }: Props) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ disabled }}
      disabled={disabled}
      style={[styles.button, disabled && styles.disabled]}
      onPress={onPress}>
      <Text style={styles.text}>{label}</Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  button: { height: 52, borderRadius: 26, backgroundColor: colors.accent, alignItems: 'center', justifyContent: 'center' },
  disabled: { opacity: 0.5 },
  text: { fontFamily: fonts.bold, fontSize: 16, color: colors.onAccent },
});

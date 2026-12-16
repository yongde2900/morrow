import { StyleSheet, Text, View } from 'react-native';

import { ErrorText } from '@/ui/FormField';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { colors, fonts } from '@/ui/theme';

type Props = { progress: number; error?: string; onRetry: () => void };

// UploadProgress 在上傳時取代發布按鈕：進度條；上傳斷掉時是訊息和「再試一次」。
export function UploadProgress({ progress, error, onRetry }: Props) {
  if (error) {
    return (
      <View style={styles.container}>
        <ErrorText alert>{error}</ErrorText>
        <PrimaryButton label="再試一次" disabled={false} onPress={onRetry} />
      </View>
    );
  }
  const percent = Math.round(progress * 100);
  return (
    <View style={styles.container}>
      <Text style={styles.text}>上傳中 {percent}%</Text>
      <View accessible accessibilityRole="progressbar" accessibilityValue={{ min: 0, max: 100, now: percent }} style={styles.track}>
        <View style={[styles.bar, { width: `${percent}%` }]} />
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  container: { gap: 12 },
  text: { fontFamily: fonts.medium, fontSize: 14, lineHeight: 20, textAlign: 'center', color: colors.ink },
  track: { height: 6, borderRadius: 3, overflow: 'hidden', backgroundColor: colors.divider },
  bar: { height: '100%', backgroundColor: colors.accent },
});

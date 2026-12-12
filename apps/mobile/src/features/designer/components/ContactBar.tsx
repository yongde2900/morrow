import { SymbolView, type SymbolViewProps } from 'expo-symbols';
import * as WebBrowser from 'expo-web-browser';
import { Linking, Pressable, StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import type { DesignerContact } from '@/api/gen/models';
import { colors, fonts } from '@/ui/theme';

import { lineUrl } from '../format';

type Props = {
  name: string;
  contact: DesignerContact;
  isOwner: boolean;
  onEdit: () => void;
};

// 裝置打不開時（例如模擬器沒有電話）不做任何事，避免未處理的 rejection。
const open = (result: Promise<unknown>) => void result.catch(() => {});

const buttonsFor = ({ lineId, instagram, phone, bookingUrl }: DesignerContact) => {
  const buttons: { label: string; icon: SymbolViewProps['name']; onPress: () => void }[] = [];
  if (lineId) {
    buttons.push({ label: 'LINE', icon: { ios: 'bubble.left', android: 'chat_bubble' }, onPress: () => open(Linking.openURL(lineUrl(lineId))) });
  }
  if (instagram) {
    buttons.push({ label: 'IG', icon: { ios: 'camera', android: 'photo_camera' }, onPress: () => open(Linking.openURL(`https://instagram.com/${instagram}`)) });
  }
  if (phone) {
    buttons.push({ label: '電話', icon: { ios: 'phone', android: 'call' }, onPress: () => open(Linking.openURL(`tel:${phone}`)) });
  }
  if (bookingUrl) {
    buttons.push({ label: '連結', icon: { ios: 'link', android: 'link' }, onPress: () => open(WebBrowser.openBrowserAsync(bookingUrl)) });
  }
  return buttons;
};

// hasContactBar 是聯繫列會不會顯示：本人一定顯示，顧客要有任一聯繫方式。
export const hasContactBar = (contact: DesignerContact, isOwner: boolean) => isOwner || buttonsFor(contact).length > 0;

// ContactBar 是設計師頁底部的聯繫列；只顯示有填的聯繫方式，第一個是主按鈕。
export function ContactBar({ name, contact, isOwner, onEdit }: Props) {
  const insets = useSafeAreaInsets();
  const buttons = buttonsFor(contact);

  if (!hasContactBar(contact, isOwner)) {
    return null;
  }

  return (
    <View style={[styles.bar, { paddingBottom: 28 + insets.bottom }]}>
      <View style={styles.heading}>
        <Text style={styles.title}>聯繫 {name} 預約</Text>
        {isOwner ? (
          <Pressable accessibilityRole="button" accessibilityLabel="編輯" hitSlop={12} onPress={onEdit}>
            <Text style={styles.edit}>編輯</Text>
          </Pressable>
        ) : null}
      </View>
      {buttons.length === 0 ? (
        <Text style={styles.empty}>還沒有聯繫方式</Text>
      ) : (
        <View style={styles.buttons}>
          {buttons.map(({ label, icon, onPress }, index) => {
            const primary = index === 0;
            return (
              <Pressable
                key={label}
                testID={primary ? 'primary-contact' : undefined}
                accessibilityRole="button"
                accessibilityLabel={label}
                style={[styles.button, primary ? styles.primary : styles.secondary]}
                onPress={onPress}>
                <SymbolView name={icon} size={16} tintColor={primary ? colors.onAccent : colors.ink} />
                <Text style={primary ? styles.primaryText : styles.secondaryText}>{label}</Text>
              </Pressable>
            );
          })}
        </View>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  bar: { paddingTop: 12, paddingHorizontal: 16, gap: 8, borderTopWidth: 1, borderTopColor: colors.divider, backgroundColor: colors.surface },
  heading: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', gap: 12 },
  title: { flexShrink: 1, fontFamily: fonts.bold, fontSize: 13, lineHeight: 18, color: colors.ink },
  edit: { fontFamily: fonts.medium, fontSize: 13, lineHeight: 18, color: colors.accent },
  empty: { fontFamily: fonts.regular, fontSize: 13, lineHeight: 18, color: colors.muted },
  buttons: { flexDirection: 'row', gap: 8 },
  button: { flex: 1, height: 48, borderRadius: 14, flexDirection: 'row', alignItems: 'center', justifyContent: 'center', gap: 4 },
  primary: { backgroundColor: colors.accent },
  secondary: { borderWidth: 1, borderColor: colors.border, backgroundColor: colors.surface },
  primaryText: { fontFamily: fonts.bold, fontSize: 14, color: colors.onAccent },
  secondaryText: { fontFamily: fonts.medium, fontSize: 13, color: colors.ink },
});

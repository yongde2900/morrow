import { Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import Animated, { SlideInDown } from 'react-native-reanimated';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { colors, fonts } from '@/ui/theme';

import { formatWorkPrice } from '../format';

export type PickableService = { id: string; name: string; price: number; priceIsStarting: boolean };

type Props = {
  services: PickableService[];
  selectedId?: string;
  onSelect: (id: string | undefined) => void; // undefined：不關聯
  onClose: () => void;
};

// ServicePickerSheet 選作品關聯的服務：做法和 M11 一樣，疊在畫面上、從底部滑出的面板，不用原生 modal。
export function ServicePickerSheet({ services, selectedId, onSelect, onClose }: Props) {
  const insets = useSafeAreaInsets();

  const row = (id: string | undefined, name: string, price?: string) => {
    const selected = id === selectedId;
    return (
      <Pressable
        key={id ?? 'none'}
        accessibilityRole="button"
        accessibilityLabel={price ? `${name} ${price}` : name}
        accessibilityState={{ selected }}
        style={styles.row}
        onPress={() => onSelect(id)}>
        <Text style={styles.name}>{name}</Text>
        {price ? <Text style={styles.price}>{price}</Text> : null}
        <Text style={styles.check}>{selected ? '✓' : ''}</Text>
      </Pressable>
    );
  };

  return (
    <View style={[StyleSheet.absoluteFill, styles.overlay, { paddingTop: insets.top + 16 }]} accessibilityViewIsModal>
      {/* 點面板外面不關閉，和 M11 一致。 */}
      <View style={[StyleSheet.absoluteFill, styles.backdrop]} />
      <Animated.View entering={SlideInDown.duration(250)} style={styles.sheet}>
        <View style={styles.grabber} />
        <View style={styles.heading}>
          <Text accessibilityRole="header" style={styles.title}>
            關聯服務
          </Text>
          <Pressable accessibilityRole="button" accessibilityLabel="關閉" style={styles.close} onPress={onClose}>
            <Text style={styles.closeText}>✕</Text>
          </Pressable>
        </View>
        <ScrollView style={styles.scroll} contentContainerStyle={{ paddingBottom: insets.bottom + 16 }} alwaysBounceVertical={false}>
          {row(undefined, '不關聯')}
          {services.map((service) => row(service.id, service.name, formatWorkPrice(service.price, service.priceIsStarting)))}
        </ScrollView>
      </Animated.View>
    </View>
  );
}

const styles = StyleSheet.create({
  overlay: { justifyContent: 'flex-end' },
  backdrop: { backgroundColor: colors.ink, opacity: 0.4 },
  sheet: { flexShrink: 1, paddingTop: 12, borderTopLeftRadius: 24, borderTopRightRadius: 24, backgroundColor: colors.ground },
  grabber: { alignSelf: 'center', width: 36, height: 4, borderRadius: 2, backgroundColor: colors.border },
  heading: { marginTop: 12, paddingHorizontal: 24, flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
  title: { fontFamily: fonts.bold, fontSize: 20, lineHeight: 28, color: colors.ink },
  close: { width: 44, height: 44, marginRight: -10, alignItems: 'center', justifyContent: 'center' },
  closeText: { fontSize: 20, color: colors.ink },
  scroll: { flexGrow: 0 },
  row: { minHeight: 52, paddingHorizontal: 24, flexDirection: 'row', alignItems: 'center', gap: 12 },
  name: { flex: 1, fontFamily: fonts.regular, fontSize: 16, lineHeight: 24, color: colors.ink },
  price: { fontFamily: fonts.regular, fontSize: 14, color: colors.muted },
  check: { width: 20, fontFamily: fonts.bold, fontSize: 16, color: colors.accent, textAlign: 'center' },
});

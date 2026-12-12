import { type ReactNode, useState } from 'react';
import { type AccessibilityActionEvent, Pressable, StyleSheet, Text, View } from 'react-native';
import { GestureDetector, ScrollView, usePanGesture } from 'react-native-gesture-handler';
import Animated, { type SharedValue, useAnimatedStyle, useSharedValue, withTiming } from 'react-native-reanimated';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import type { DesignerService } from '@/api/gen/models';
import { ErrorText } from '@/ui/FormField';
import { colors, fonts } from '@/ui/theme';

import { designerErrorMessage } from '../errors';
import { formatServiceMeta } from '../format';
import { useReorderServices } from '../hooks/useServiceItems';
import { maxServices, tooManyServicesMessage } from '../validation';
import { ServiceSheet } from './ServiceSheet';

type Props = {
  header?: ReactNode; // 標題上方：頁面放返回鍵
  services: DesignerService[];
};

// 卡片固定高度，拖曳時才能用位移算出目標位置。
const cardHeight = 72;
const gap = 12;
const step = cardHeight + gap;
// 卡片高度固定，限制字體放大倍率，文字才不會超出卡片。
const maxFontScale = 1.3;

const moveActions = [
  { name: 'moveUp', label: '上移' },
  { name: 'moveDown', label: '下移' },
];

// ServiceList 是服務項目（M10）；編輯面板（M11）疊在它上面。
export function ServiceList({ header, services }: Props) {
  const insets = useSafeAreaInsets();
  const [editing, setEditing] = useState<DesignerService | 'new' | null>(null);
  // 排序送出後到清單更新前，先照這個順序顯示。
  const [pendingOrder, setPendingOrder] = useState<string[] | null>(null);
  const [dragging, setDragging] = useState(false);
  const dragFrom = useSharedValue(-1);
  const dragOffset = useSharedValue(0);
  const reorder = useReorderServices();

  // 排序送出後才新增的服務不在 pendingOrder 裡，接在後面。
  const shown = pendingOrder
    ? [
        ...pendingOrder.flatMap((id) => services.filter((service) => service.id === id)),
        ...services.filter((service) => !pendingOrder.includes(service.id)),
      ]
    : services;
  const full = services.length >= maxServices;

  const move = (from: number, to: number) => {
    // 上一次排序還沒回來時不再送，避免後送的先到。
    if (pendingOrder || to < 0 || to >= shown.length || from === to) {
      return;
    }
    const ids = shown.map((service) => service.id);
    ids.splice(to, 0, ...ids.splice(from, 1));
    setPendingOrder(ids);
    // 成功時清單已經重新取得；失敗時清掉就回到原本的順序。
    reorder.mutate({ data: { serviceIds: ids } }, { onSettled: () => setPendingOrder(null) });
  };

  return (
    <View style={[styles.screen, { paddingTop: insets.top }]}>
      <ScrollView scrollEnabled={!dragging} contentContainerStyle={[styles.content, { paddingBottom: insets.bottom + 24 }]}>
        {header ? <View style={styles.header}>{header}</View> : null}
        <Text accessibilityRole="header" style={styles.title}>
          服務項目
        </Text>
        <Text style={styles.description}>顧客會在設計師頁的「服務價目」看到這些項目。新增、修改、刪除和排序都會立刻儲存。</Text>
        <View style={styles.list}>
          {shown.length > 0 ? <Text style={styles.hint}>按住右側拖曳排序</Text> : null}
          <ErrorText alert>{reorder.error ? designerErrorMessage(reorder.error) : null}</ErrorText>
          {shown.map((service, index) => (
            <ServiceCard
              key={service.id}
              service={service}
              index={index}
              count={shown.length}
              dragFrom={dragFrom}
              dragOffset={dragOffset}
              onDragging={setDragging}
              onMove={move}
              onPress={() => setEditing(service)}
            />
          ))}
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="新增服務"
            accessibilityState={{ disabled: full }}
            disabled={full}
            style={[styles.add, full && styles.addDisabled]}
            onPress={() => setEditing('new')}>
            <Text style={styles.addText}>＋ 新增服務</Text>
          </Pressable>
          {full ? <Text style={styles.limit}>{tooManyServicesMessage}</Text> : null}
        </View>
      </ScrollView>
      {editing ? <ServiceSheet service={editing === 'new' ? undefined : editing} onClose={() => setEditing(null)} /> : null}
    </View>
  );
}

type CardProps = {
  service: DesignerService;
  index: number;
  count: number;
  // 正在拖曳的卡片原本的位置（沒有時是 -1）和手指的垂直位移；所有卡片共用。
  dragFrom: SharedValue<number>;
  dragOffset: SharedValue<number>;
  onDragging: (dragging: boolean) => void;
  onMove: (from: number, to: number) => void;
  onPress: () => void;
};

// dropIndex 是放開時卡片會落在第幾個。
const dropIndex = (from: number, offset: number, count: number) => {
  'worklet';
  return Math.min(count - 1, Math.max(0, from + Math.round(offset / step)));
};

function ServiceCard({ service, index, count, dragFrom, dragOffset, onDragging, onMove, onPress }: CardProps) {
  const pan = usePanGesture({
    testID: `drag-${service.id}`,
    runOnJS: true,
    activateAfterLongPress: 150,
    onActivate: () => {
      dragFrom.set(index);
      onDragging(true);
    },
    onUpdate: (event) => dragOffset.set(event.translationY),
    onDeactivate: (event) => {
      if (!event.canceled) {
        onMove(index, dropIndex(index, event.translationY, count));
      }
    },
    onFinalize: () => {
      dragFrom.set(-1);
      dragOffset.set(0);
      onDragging(false);
    },
  });

  const animatedStyle = useAnimatedStyle(() => {
    const from = dragFrom.get();
    // 放開後不做動畫：清單同時換成新順序。
    if (from < 0) {
      return { zIndex: 0, transform: [{ translateY: 0 }] };
    }
    if (from === index) {
      return { zIndex: 1, transform: [{ translateY: dragOffset.get() }] };
    }
    const to = dropIndex(from, dragOffset.get(), count);
    const shift = from < index && index <= to ? -step : to <= index && index < from ? step : 0;
    return { zIndex: 0, transform: [{ translateY: withTiming(shift) }] };
  });

  const accessibility = {
    accessibilityRole: 'button' as const,
    accessibilityActions: moveActions,
    onAccessibilityAction: ({ nativeEvent }: AccessibilityActionEvent) =>
      onMove(index, index + (nativeEvent.actionName === 'moveUp' ? -1 : 1)),
  };

  return (
    <Animated.View style={[styles.card, animatedStyle]}>
      <Pressable {...accessibility} style={styles.cardText} onPress={onPress}>
        <Text testID="service-name" numberOfLines={1} maxFontSizeMultiplier={maxFontScale} style={styles.name}>
          {service.name}
        </Text>
        <Text numberOfLines={1} maxFontSizeMultiplier={maxFontScale} style={styles.meta}>
          {formatServiceMeta(service)}
        </Text>
      </Pressable>
      <GestureDetector gesture={pan}>
        {/* 上移／下移由卡片本體提供，把手不再讓 VoiceOver 停一次。 */}
        <View accessible={false} style={styles.handle}>
          {[0, 1, 2].map((row) => (
            <View key={row} style={styles.dotRow}>
              <View style={styles.dot} />
              <View style={styles.dot} />
            </View>
          ))}
        </View>
      </GestureDetector>
    </Animated.View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.ground },
  content: { paddingTop: 16, paddingHorizontal: 24 },
  header: { alignItems: 'flex-start' },
  title: { fontFamily: fonts.bold, fontSize: 26, lineHeight: 36, color: colors.ink, marginTop: 12 },
  description: { fontFamily: fonts.regular, fontSize: 14, lineHeight: 22, color: colors.muted, marginTop: 8 },
  list: { marginTop: 24, gap },
  hint: { alignSelf: 'flex-end', fontFamily: fonts.regular, fontSize: 12, lineHeight: 18, color: colors.muted },
  card: {
    height: cardHeight,
    paddingLeft: 16,
    paddingRight: 4,
    borderRadius: 16,
    borderWidth: 1,
    borderColor: colors.divider,
    backgroundColor: colors.surface,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
  },
  cardText: { flex: 1, alignSelf: 'stretch', justifyContent: 'center', gap: 2 },
  name: { fontFamily: fonts.bold, fontSize: 15, lineHeight: 22, color: colors.ink },
  meta: { fontFamily: fonts.regular, fontSize: 12, lineHeight: 18, color: colors.muted },
  handle: { width: 44, height: 44, alignItems: 'center', justifyContent: 'center', gap: 3 },
  dotRow: { flexDirection: 'row', gap: 3 },
  dot: { width: 3, height: 3, borderRadius: 1.5, backgroundColor: colors.muted },
  add: { height: 48, borderRadius: 16, borderWidth: 1, borderStyle: 'dashed', borderColor: colors.border, alignItems: 'center', justifyContent: 'center' },
  addDisabled: { opacity: 0.5 },
  addText: { fontFamily: fonts.medium, fontSize: 15, color: colors.accent },
  limit: { textAlign: 'center', fontFamily: fonts.regular, fontSize: 12, lineHeight: 18, color: colors.muted },
});

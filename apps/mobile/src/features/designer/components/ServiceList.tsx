import { type ReactNode, useRef, useState } from 'react';
import { type AccessibilityActionEvent, Pressable, StyleSheet, Text, View } from 'react-native';
import { GestureDetector, ScrollView, usePanGesture } from 'react-native-gesture-handler';
import Animated, {
  measure,
  scrollTo,
  type SharedValue,
  useAnimatedRef,
  useAnimatedStyle,
  useFrameCallback,
  useSharedValue,
  withTiming,
} from 'react-native-reanimated';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import type { DesignerService } from '@/api/gen/models';
import { ErrorText } from '@/ui/FormField';
import { colors, fonts } from '@/ui/theme';

import { autoScrollSpeed, cardGap, cardHeight, cardStep, targetIndex } from '../dragScroll';
import { designerErrorMessage } from '../errors';
import { formatServiceMeta } from '../format';
import { useReorderServices } from '../hooks/useServiceItems';
import { maxServices, tooManyServicesMessage } from '../validation';
import { ServiceSheet } from './ServiceSheet';

type Props = {
  header?: ReactNode; // 標題上方：頁面放返回鍵
  services: DesignerService[];
};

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
  // 手指在畫面上的垂直位置，和拖曳開始後清單捲動的量。
  const fingerY = useSharedValue(0);
  const scrollDelta = useSharedValue(0);
  const scrollStart = useSharedValue(0);
  const contentHeight = useSharedValue(0);
  const scrollRef = useAnimatedRef<ScrollView>();
  const scrollY = useRef(0);
  const reorder = useReorderServices();

  // 排序送出後才新增的服務不在 pendingOrder 裡，接在後面。
  const shown = pendingOrder
    ? [
        ...pendingOrder.flatMap((id) => services.filter((service) => service.id === id)),
        ...services.filter((service) => !pendingOrder.includes(service.id)),
      ]
    : services;
  const full = services.length >= maxServices;

  // 手指停在邊緣時沒有手勢事件，所以每一格畫面檢查一次要不要捲動。
  const autoScroll = useFrameCallback((frame) => {
    'worklet';
    if (dragFrom.get() < 0) {
      return;
    }
    const viewport = measure(scrollRef);
    if (!viewport) {
      return;
    }
    const speed = autoScrollSpeed(fingerY.get(), viewport.pageY, viewport.height);
    if (speed === 0) {
      return;
    }
    const current = scrollStart.get() + scrollDelta.get();
    const max = Math.max(0, contentHeight.get() - viewport.height);
    // 掉格時限制一次捲動的量。
    const seconds = Math.min(frame.timeSincePreviousFrame ?? 16, 32) / 1000;
    const next = Math.min(max, Math.max(0, current + speed * seconds));
    if (next !== current) {
      scrollTo(scrollRef, 0, next, false);
      scrollDelta.set(next - scrollStart.get());
    }
  }, false);

  const startDrag = (index: number, y: number) => {
    scrollStart.set(scrollY.current);
    scrollDelta.set(0);
    fingerY.set(y);
    dragFrom.set(index);
    setDragging(true);
    autoScroll.setActive(true);
  };

  const moveDrag = (translationY: number, y: number) => {
    dragOffset.set(translationY);
    fingerY.set(y);
  };

  const endDrag = () => {
    autoScroll.setActive(false);
    dragFrom.set(-1);
    dragOffset.set(0);
    scrollDelta.set(0);
    setDragging(false);
  };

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
      <ScrollView
        ref={scrollRef}
        scrollEnabled={!dragging}
        scrollEventThrottle={16}
        onScroll={(event) => {
          scrollY.current = event.nativeEvent.contentOffset.y;
        }}
        onContentSizeChange={(_, height) => contentHeight.set(height)}
        contentContainerStyle={[styles.content, { paddingBottom: insets.bottom + 24 }]}>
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
              scrollDelta={scrollDelta}
              onDragStart={startDrag}
              onDragMove={moveDrag}
              onDragEnd={endDrag}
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
  // 正在拖曳的卡片原本的位置（沒有時是 -1）、手指的垂直位移和清單捲動的量；所有卡片共用。
  dragFrom: SharedValue<number>;
  dragOffset: SharedValue<number>;
  scrollDelta: SharedValue<number>;
  onDragStart: (index: number, fingerY: number) => void;
  onDragMove: (translationY: number, fingerY: number) => void;
  onDragEnd: () => void;
  onMove: (from: number, to: number) => void;
  onPress: () => void;
};

function ServiceCard(props: CardProps) {
  const { service, index, count, dragFrom, dragOffset, scrollDelta, onDragStart, onDragMove, onDragEnd, onMove, onPress } = props;
  const pan = usePanGesture({
    testID: `drag-${service.id}`,
    runOnJS: true,
    activateAfterLongPress: 150,
    onActivate: (event) => onDragStart(index, event.absoluteY),
    onUpdate: (event) => onDragMove(event.translationY, event.absoluteY),
    onDeactivate: (event) => {
      if (!event.canceled) {
        onMove(index, targetIndex(index, event.translationY, scrollDelta.get(), count));
      }
    },
    onFinalize: onDragEnd,
  });

  const animatedStyle = useAnimatedStyle(() => {
    const from = dragFrom.get();
    // 放開後不做動畫：清單同時換成新順序。
    if (from < 0) {
      return { zIndex: 0, transform: [{ translateY: 0 }] };
    }
    if (from === index) {
      // 加上捲動量，卡片才會跟著手指留在原地。
      return { zIndex: 1, transform: [{ translateY: dragOffset.get() + scrollDelta.get() }] };
    }
    const to = targetIndex(from, dragOffset.get(), scrollDelta.get(), count);
    const shift = from < index && index <= to ? -cardStep : to <= index && index < from ? cardStep : 0;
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
  list: { marginTop: 24, gap: cardGap },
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

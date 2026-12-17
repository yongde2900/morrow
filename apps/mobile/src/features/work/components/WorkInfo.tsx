import { LinearGradient } from 'expo-linear-gradient';
import type { ReactNode } from 'react';
import { Pressable, ScrollView, StyleSheet, Text, useWindowDimensions, View, type StyleProp, type TextStyle } from 'react-native';

import type { Work } from '@/api/gen/models';
import { colors, fonts } from '@/ui/theme';

import { formatWorkPrice } from '../format';

type Props = {
  work: Work;
  expanded: boolean;
  onToggleExpanded: () => void;
  onOpenDesigner: () => void;
  onContact: () => void;
  bottomInset: number; // 資訊區底部留白：播放頁是 safe area，影片流是分頁列上方
};

// WorkInfo 是影片上的資訊：預設收合，輕觸名字以外的地方展開。
export function WorkInfo({ work, expanded, onToggleExpanded, onOpenDesigner, onContact, bottomInset }: Props) {
  const { height } = useWindowDimensions();
  const description = work.description;
  const tags = work.tags.map((tag) => `#${tag.name}`);
  const expandable = Boolean(description) || tags.length > 0 || Boolean(work.service);

  const lines = (value: string, style: StyleProp<TextStyle>) => (
    <Text style={style} numberOfLines={expanded ? undefined : 1}>
      {value}
    </Text>
  );

  let body: ReactNode = null;
  if (expandable) {
    const text = (
      <>
        {description ? lines(description, styles.text) : null}
        {/* 收合時標籤只在沒有描述時代替第二行。 */}
        {tags.length > 0 && (expanded || !description) ? (
          <View style={[styles.tagRow, expanded ? styles.tagRowWrap : styles.tagRowClip]}>
            {tags.map((tag) => (
              <View key={tag} style={styles.tag}>
                <Text style={styles.tagText}>{tag}</Text>
              </View>
            ))}
          </View>
        ) : null}
      </>
    );
    const toggle = (
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={expanded ? '收合作品資訊' : '展開作品資訊'}
        accessibilityState={{ expanded }}
        onPress={onToggleExpanded}
      >
        <View style={styles.content}>{text}</View>
      </Pressable>
    );
    // 服務卡放在切換按鈕外面：iOS 會把可存取元件的子樹合併，放在裡面時聯繫設計師按鈕無法單獨操作。
    const card = work.service ? (
      <View style={styles.service}>
        <View style={styles.serviceInfo}>
          <Text style={styles.serviceLead}>{`${work.designer.displayName} 的這項服務`}</Text>
          <Text style={styles.serviceName}>
            {`${work.service.name} · ${formatWorkPrice(work.service.price, work.service.priceIsStarting)}`}
          </Text>
        </View>
        <Pressable accessibilityRole="button" accessibilityLabel="聯繫設計師" style={styles.contact} onPress={onContact}>
          <Text style={styles.contactText}>聯繫設計師</Text>
        </Pressable>
      </View>
    ) : null;
    body = expanded ? (
      <ScrollView style={{ maxHeight: height / 2 }} contentContainerStyle={styles.content}>
        {toggle}
        {card}
      </ScrollView>
    ) : (
      toggle
    );
  }

  return (
    <View pointerEvents="box-none" style={[styles.info, { paddingBottom: bottomInset + 16 }]}>
      <LinearGradient pointerEvents="none" colors={['transparent', 'rgba(0,0,0,0.6)']} style={StyleSheet.absoluteFill} />
      <Pressable accessibilityRole="button" accessibilityLabel={work.designer.displayName} onPress={onOpenDesigner}>
        <Text style={styles.designer}>{work.designer.displayName}</Text>
      </Pressable>
      {body}
    </View>
  );
}

const styles = StyleSheet.create({
  info: { position: 'absolute', left: 0, right: 0, bottom: 0, paddingHorizontal: 24, paddingTop: 48, gap: 8 },
  content: { gap: 8 },
  designer: { fontFamily: fonts.bold, fontSize: 18, lineHeight: 26, color: colors.onAccent },
  text: { fontFamily: fonts.regular, fontSize: 15, lineHeight: 22, color: colors.onAccent },
  tagRow: { flexDirection: 'row', gap: 8 },
  tagRowWrap: { flexWrap: 'wrap' },
  tagRowClip: { flexWrap: 'nowrap', overflow: 'hidden' },
  tag: { height: 28, paddingHorizontal: 12, borderRadius: 14, justifyContent: 'center', backgroundColor: 'rgba(255,255,255,0.16)' },
  tagText: { fontFamily: fonts.regular, fontSize: 13, color: colors.onAccent },
  service: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    alignSelf: 'stretch',
    gap: 12,
    marginTop: 4,
    minHeight: 64,
    paddingLeft: 16,
    paddingRight: 10,
    paddingVertical: 10,
    borderRadius: 18,
    borderWidth: 1,
    borderColor: 'rgba(255,255,255,0.2)',
    backgroundColor: 'rgba(255,255,255,0.14)',
  },
  serviceInfo: { flexShrink: 1, gap: 2 },
  serviceLead: { fontFamily: fonts.regular, fontSize: 12, lineHeight: 16, color: colors.onDarkMuted },
  serviceName: { fontFamily: fonts.bold, fontSize: 14, lineHeight: 20, color: colors.onAccent },
  contact: { flexShrink: 0, height: 44, paddingHorizontal: 20, borderRadius: 22, alignItems: 'center', justifyContent: 'center', backgroundColor: colors.accent },
  contactText: { fontFamily: fonts.bold, fontSize: 15, color: colors.onAccent },
});

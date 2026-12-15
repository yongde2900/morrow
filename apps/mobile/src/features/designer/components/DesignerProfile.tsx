import { type ReactNode, useState } from 'react';
import { Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import type { DesignerProfile as Profile } from '@/api/gen/models';
import { colors, fonts } from '@/ui/theme';

import { formatServiceMeta } from '../format';
import { skillOptions } from '../skills';
import { ContactBar, hasContactBar } from './ContactBar';

type Props = {
  header?: ReactNode; // 標題列左側：頁面放返回鍵
  profile: Profile;
  works: ReactNode; // 作品分頁的內容：由頁面組合，designer 不 import work
  onWorksEndReached?: () => void; // 作品分頁捲到底
  isOwner: boolean;
  onEditContact: () => void;
  onManageServices: () => void;
};

const tabs = [
  { value: 'works', label: '作品' },
  { value: 'services', label: '服務價目' },
] as const;

// DesignerProfile 是設計師頁（M3）。
export function DesignerProfile({ header, profile, works, onWorksEndReached, isOwner, onEditContact, onManageServices }: Props) {
  const insets = useSafeAreaInsets();
  const [tab, setTab] = useState<(typeof tabs)[number]['value']>('works');
  const { displayName, instagram, services } = profile;
  const skills = skillOptions
    .filter((option) => profile.skills.includes(option.value))
    .map((option) => option.label)
    .join(' · ');

  return (
    <View style={[styles.screen, { paddingTop: insets.top }]}>
      <View style={styles.titleBar}>
        <View style={styles.side}>{header}</View>
        <Text style={styles.title} numberOfLines={1}>
          {instagram ? `@${instagram}` : displayName}
        </Text>
        <View style={styles.side} />
      </View>
      {/* 聯繫列顯示時它自己避開底部 safe area。 */}
      <ScrollView
        testID="profile-content"
        scrollEventThrottle={100}
        onScroll={({ nativeEvent: { contentOffset, contentSize, layoutMeasurement } }) => {
          if (tab === 'works' && contentOffset.y + layoutMeasurement.height >= contentSize.height - 200) {
            onWorksEndReached?.();
          }
        }}
        contentContainerStyle={[styles.content, { paddingBottom: (hasContactBar(profile, isOwner) ? 0 : insets.bottom) + 16 }]}>
        <View style={styles.identity}>
          <View style={styles.avatar}>
            {/* Array.from：不把代理對（例如 emoji）切一半。 */}
            <Text style={styles.initial}>{Array.from(displayName)[0]}</Text>
          </View>
          <View style={styles.names}>
            <Text accessibilityRole="header" style={styles.name}>
              {displayName}
            </Text>
            <Text style={styles.skills}>{skills}</Text>
          </View>
        </View>

        <View accessibilityRole="tablist" style={styles.tabs}>
          {tabs.map(({ value, label }) => {
            const selected = tab === value;
            return (
              <Pressable
                key={value}
                accessibilityRole="tab"
                accessibilityLabel={label}
                accessibilityState={{ selected }}
                style={[styles.tab, selected && styles.tabSelected]}
                onPress={() => setTab(value)}>
                <Text style={selected ? styles.tabTextSelected : styles.tabText}>{label}</Text>
              </Pressable>
            );
          })}
        </View>

        {tab === 'works' ? (
          works
        ) : (
          <View style={styles.services}>
            {isOwner ? (
              <Pressable accessibilityRole="button" style={styles.manage} onPress={onManageServices}>
                <Text style={styles.manageText}>管理服務項目</Text>
              </Pressable>
            ) : null}
            {services.length === 0 ? <Text style={styles.empty}>還沒有服務項目</Text> : null}
            {services.map((service) => (
              <View key={service.id} style={styles.card}>
                <Text style={styles.serviceName}>{service.name}</Text>
                <Text style={styles.serviceMeta}>{formatServiceMeta(service)}</Text>
              </View>
            ))}
          </View>
        )}
      </ScrollView>
      <ContactBar name={displayName} contact={profile} isOwner={isOwner} onEdit={onEditContact} />
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.ground },
  titleBar: { height: 44, paddingHorizontal: 16, flexDirection: 'row', alignItems: 'center' },
  side: { width: 44 },
  title: { flex: 1, textAlign: 'center', fontFamily: fonts.bold, fontSize: 15, color: colors.ink },
  content: { paddingHorizontal: 16 },
  identity: { marginTop: 8, flexDirection: 'row', alignItems: 'center', gap: 14 },
  avatar: { width: 80, height: 80, borderRadius: 40, backgroundColor: colors.avatar, alignItems: 'center', justifyContent: 'center' },
  initial: { fontFamily: fonts.bold, fontSize: 30, color: colors.ink },
  names: { flex: 1, gap: 4 },
  name: { fontFamily: fonts.bold, fontSize: 22, lineHeight: 28, color: colors.ink },
  skills: { fontFamily: fonts.regular, fontSize: 13, lineHeight: 18, color: colors.muted },
  tabs: { marginTop: 20, flexDirection: 'row', gap: 24, borderBottomWidth: 1, borderBottomColor: colors.divider },
  tab: { height: 44, justifyContent: 'center', borderBottomWidth: 2, borderBottomColor: 'transparent' },
  tabSelected: { borderBottomColor: colors.accent },
  tabText: { fontFamily: fonts.medium, fontSize: 15, color: colors.muted },
  tabTextSelected: { fontFamily: fonts.bold, fontSize: 15, color: colors.ink },
  empty: { marginTop: 32, textAlign: 'center', fontFamily: fonts.regular, fontSize: 14, lineHeight: 22, color: colors.muted },
  services: { marginTop: 16, gap: 10 },
  manage: { height: 44, borderRadius: 22, borderWidth: 1, borderColor: colors.accent, alignItems: 'center', justifyContent: 'center' },
  manageText: { fontFamily: fonts.medium, fontSize: 14, color: colors.ink },
  card: { minHeight: 72, justifyContent: 'center', paddingVertical: 12, paddingHorizontal: 16, borderRadius: 16, borderWidth: 1, borderColor: colors.divider, backgroundColor: colors.surface },
  serviceName: { fontFamily: fonts.bold, fontSize: 15, lineHeight: 22, color: colors.ink },
  serviceMeta: { fontFamily: fonts.regular, fontSize: 12, lineHeight: 18, color: colors.muted },
});

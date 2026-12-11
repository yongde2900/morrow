import type { ReactNode } from 'react';
import { Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import type { DesignerApplication } from '@/api/gen/models';
import { colors, fonts } from '@/ui/theme';

import { skillOptions } from '../skills';

type Props = {
  header?: ReactNode; // 標題上方：頁面放返回鍵
  application: DesignerApplication;
  onReapply: () => void;
};

const titles = { pending: '審核中', rejected: '申請未通過', approved: '你已經是設計師' };

// YYYY/MM/DD，用裝置的時區。
const formatDate = (iso: string) => {
  const date = new Date(iso);
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${date.getFullYear()}/${pad(date.getMonth() + 1)}/${pad(date.getDate())}`;
};

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <View style={styles.row}>
      <Text style={styles.label}>{label}</Text>
      {children}
    </View>
  );
}

// ApplicationStatus 顯示最近一筆申請的審核狀態。
export function ApplicationStatus({ header, application, onReapply }: Props) {
  const insets = useSafeAreaInsets();
  const { status } = application;

  return (
    <View style={[styles.screen, { paddingTop: insets.top }]}>
      <ScrollView contentContainerStyle={[styles.content, { paddingBottom: insets.bottom + 32 }]} alwaysBounceVertical={false}>
        {header ? <View style={styles.header}>{header}</View> : null}
        <Text style={styles.title}>{titles[status]}</Text>
        {status === 'pending' ? (
          <>
            <Text style={styles.description}>我們會在 3 個工作天內回覆。</Text>
            <View style={styles.card}>
              <Row label="送出時間">
                <Text style={styles.value}>{formatDate(application.createdAt)}</Text>
              </Row>
              <Row label="姓名或稱呼">
                <Text style={styles.value}>{application.displayName}</Text>
              </Row>
              <Row label="任職店家">
                <Text style={styles.value}>{application.shopName}</Text>
              </Row>
              <Row label="Instagram 帳號">
                <Text style={styles.value}>@{application.instagram}</Text>
              </Row>
              <Row label="擅長項目">
                <View style={styles.tags}>
                  {skillOptions
                    .filter((option) => application.skills.includes(option.value))
                    .map((option) => (
                      <View key={option.value} style={styles.tag}>
                        <Text style={styles.tagText}>{option.label}</Text>
                      </View>
                    ))}
                </View>
              </Row>
            </View>
          </>
        ) : null}
        {status === 'rejected' ? (
          <>
            <View style={styles.card}>
              <Row label="駁回原因">
                <Text style={styles.value}>{application.rejectionReason}</Text>
              </Row>
            </View>
            <Pressable accessibilityRole="button" style={styles.button} onPress={onReapply}>
              <Text style={styles.buttonText}>重新申請</Text>
            </Pressable>
          </>
        ) : null}
      </ScrollView>
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.ground },
  content: { paddingTop: 16, paddingHorizontal: 24 },
  header: { alignItems: 'flex-start' },
  title: { fontFamily: fonts.bold, fontSize: 26, lineHeight: 36, color: colors.ink, marginTop: 12 },
  description: { fontFamily: fonts.regular, fontSize: 14, lineHeight: 22, color: colors.muted, marginTop: 8 },
  card: { marginTop: 24, padding: 16, gap: 16, borderRadius: 12, borderWidth: 1, borderColor: colors.divider, backgroundColor: colors.surface },
  row: { gap: 6 },
  label: { fontFamily: fonts.medium, fontSize: 13, lineHeight: 18, color: colors.muted },
  value: { fontFamily: fonts.regular, fontSize: 16, lineHeight: 24, color: colors.ink },
  tags: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  tag: { paddingVertical: 6, paddingHorizontal: 14, borderRadius: 18, backgroundColor: colors.chip },
  tagText: { fontFamily: fonts.medium, fontSize: 13, color: colors.ink },
  button: { marginTop: 24, height: 52, borderRadius: 26, backgroundColor: colors.accent, alignItems: 'center', justifyContent: 'center' },
  buttonText: { fontFamily: fonts.bold, fontSize: 16, color: colors.onAccent },
});

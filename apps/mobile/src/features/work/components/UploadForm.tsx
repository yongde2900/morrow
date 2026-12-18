import { useRef, useState, type ReactNode } from 'react';
import { ActivityIndicator, Keyboard, KeyboardAvoidingView, Platform, Pressable, ScrollView, StyleSheet, Text, TextInput, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { ErrorText } from '@/ui/FormField';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { colors, fonts } from '@/ui/theme';
import { useKeyboardAwareScroll } from '@/ui/useKeyboardAwareScroll';

import { tagsMessage } from '../errors';
import { formatWorkPrice } from '../format';
import { pickVideo, type PickedVideo } from '../pickVideo';
import { CoverPicker, defaultCoverTimeMs, type CoverPickerHandle } from './CoverPicker';
import { ServicePickerSheet, type PickableService } from './ServicePickerSheet';
import { TagPicker } from './TagPicker';

export type UploadDraft = { video: PickedVideo; coverTimeMs: number; description: string; tags: string[]; serviceId?: string };

type Props = {
  header?: ReactNode; // 表單上方：頁面放返回鍵
  services: PickableService[];
  submitting: boolean;
  error?: string;
  progress?: ReactNode; // 上傳中取代底部的錯誤訊息和發布按鈕
  onSubmit: (draft: UploadDraft) => void;
};

const maxDescription = 300;
const maxLines = 10;
const pickErrors = {
  invalid: '影片要是 120 秒以內的直式影片',
  unreadable: '影片讀取失敗，請再試一次',
  'too-large': '影片檔案需要在 1 GiB 以內',
} as const;

function Preparing() {
  return (
    <View style={styles.preparing}>
      <ActivityIndicator accessibilityLabel="正在準備影片" color={colors.accent} />
      <Text style={styles.hint}>正在準備影片…</Text>
    </View>
  );
}

// UploadForm 是上傳作品表單（D3 刪減版），只負責畫面和輸入，不呼叫上傳 API。
export function UploadForm({ header, services, submitting, error, progress, onSubmit }: Props) {
  const [video, setVideo] = useState<PickedVideo>();
  const [pickError, setPickError] = useState<keyof typeof pickErrors>();
  const [pickCount, setPickCount] = useState(0);
  const [preparing, setPreparing] = useState(false);
  const [coverTimeMs, setCoverTimeMs] = useState(0);
  const coverPicker = useRef<CoverPickerHandle>(null);
  const [description, setDescription] = useState('');
  const [tags, setTags] = useState<string[]>([]);
  const [serviceId, setServiceId] = useState<string>();
  const [choosingService, setChoosingService] = useState(false);
  const [tagsMissing, setTagsMissing] = useState(false);
  const insets = useSafeAreaInsets();
  const { scrollRef, bottomPadding, onContentSizeChange } = useKeyboardAwareScroll();

  const choose = async () => {
    // 選完後 iOS 要先匯出影片，期間顯示準備中；picker 匯出或下載失敗時會 reject。
    setPreparing(true);
    const picked = await pickVideo()
      .catch(() => 'unreadable' as const)
      .finally(() => setPreparing(false));
    if (picked === 'cancelled') {
      return;
    }
    if (typeof picked === 'string') {
      setPickError(picked);
      return;
    }
    setPickError(undefined);
    setVideo(picked);
    setPickCount((count) => count + 1);
    setCoverTimeMs(defaultCoverTimeMs(picked.durationMs));
  };

  const submit = () => {
    if (submitting || preparing || !video) {
      return;
    }
    setTagsMissing(tags.length === 0);
    if (tags.length > 0) {
      // 影片還在播就停在當下那一格當封面。
      const cover = coverPicker.current?.stopPlayback() ?? coverTimeMs;
      onSubmit({ video, coverTimeMs: cover, description, tags, serviceId });
    }
  };

  const changeDescription = (text: string) => {
    if (text.length <= maxDescription && text.split('\n').length <= maxLines) {
      setDescription(text);
    }
  };

  const service = services.find((item) => item.id === serviceId);

  return (
    <KeyboardAvoidingView style={styles.screen} behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
      {/* accessible={false}：不要把整個畫面合併成一個無障礙元素。 */}
      <Pressable accessible={false} style={[styles.fill, { paddingTop: insets.top }]} onPress={() => Keyboard.dismiss()}>
        <ScrollView
          ref={scrollRef}
          style={styles.fill}
          contentContainerStyle={styles.content}
          keyboardShouldPersistTaps="handled"
          alwaysBounceVertical={false}
          onContentSizeChange={onContentSizeChange}>
          {header ? <View style={styles.header}>{header}</View> : null}
          <View style={styles.titleRow}>
            <Text style={styles.title}>上傳作品</Text>
            {video ? (
              <Pressable
                accessibilityRole="button"
                accessibilityState={{ disabled: submitting || preparing }}
                disabled={submitting || preparing}
                style={styles.change}
                onPress={choose}>
                <Text style={styles.changeText}>更換影片</Text>
              </Pressable>
            ) : null}
          </View>

          {video ? (
            <View style={[styles.form, styles.videoForm]}>
              <Text style={styles.hint}>拖曳進度條選封面，停在哪一格就用哪一格。</Text>
              {/* key：每次選影片都重新建立，封面回到預設秒數（即使 uri 相同）。 */}
              {preparing ? (
                <Preparing />
              ) : (
                <CoverPicker key={pickCount} ref={coverPicker} video={video} disabled={submitting} onChange={setCoverTimeMs} />
              )}
              {pickError ? <ErrorText>{pickErrors[pickError]}</ErrorText> : null}

              <View style={styles.field}>
                <Text style={styles.label}>作品描述</Text>
                <TextInput
                  accessibilityLabel="作品描述"
                  style={[styles.input, styles.description]}
                  multiline
                  maxLength={maxDescription}
                  editable={!submitting}
                  placeholder="說說這件作品"
                  placeholderTextColor={colors.muted}
                  value={description}
                  onChangeText={changeDescription}
                />
                <Text style={styles.count}>
                  {description.length} / {maxDescription}
                </Text>
              </View>

              <TagPicker
                value={tags}
                disabled={submitting}
                onChange={(next) => {
                  setTags(next);
                  setTagsMissing(false);
                }}
              />

              {services.length > 0 ? (
                <Pressable
                  accessibilityRole="button"
                  accessibilityLabel={`關聯服務（選填）${service ? service.name : '不關聯'}`}
                  accessibilityState={{ disabled: submitting }}
                  disabled={submitting}
                  style={styles.serviceRow}
                  onPress={() => {
                    Keyboard.dismiss();
                    setChoosingService(true);
                  }}>
                  <Text style={styles.label}>關聯服務（選填）</Text>
                  <Text style={styles.serviceValue}>
                    {service ? `${service.name}　${formatWorkPrice(service.price, service.priceIsStarting)}` : '不關聯'}
                  </Text>
                </Pressable>
              ) : null}
            </View>
          ) : (
            <View style={styles.form}>
              <Text style={styles.hint}>選一支 120 秒以內的直式影片。</Text>
              <PrimaryButton label="選擇影片" disabled={submitting || preparing} onPress={choose} />
              {preparing ? <Preparing /> : null}
              {pickError ? <ErrorText>{pickErrors[pickError]}</ErrorText> : null}
            </View>
          )}
        </ScrollView>
        {video ? (
          <View style={[styles.bottom, { paddingBottom: bottomPadding }]}>
            {progress ?? (
              <>
                <ErrorText alert>{error ?? (tagsMissing ? tagsMessage : undefined)}</ErrorText>
                <PrimaryButton label="發布作品" disabled={submitting} onPress={submit} />
              </>
            )}
          </View>
        ) : null}
      </Pressable>
      {choosingService ? (
        <ServicePickerSheet
          services={services}
          selectedId={serviceId}
          onSelect={(id) => {
            setServiceId(id);
            setChoosingService(false);
          }}
          onClose={() => setChoosingService(false)}
        />
      ) : null}
    </KeyboardAvoidingView>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.ground },
  fill: { flex: 1 },
  content: { paddingTop: 16, paddingHorizontal: 24, paddingBottom: 16 },
  header: { alignItems: 'flex-start' },
  titleRow: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 16, marginTop: 12 },
  title: { fontFamily: fonts.bold, fontSize: 26, lineHeight: 36, color: colors.ink },
  form: { marginTop: 24, gap: 16 },
  videoForm: { marginTop: 8 },
  preparing: { alignItems: 'center', gap: 12, paddingVertical: 24 },
  hint: { fontFamily: fonts.regular, fontSize: 14, lineHeight: 22, color: colors.muted },
  change: { minHeight: 44, minWidth: 64, alignItems: 'flex-end', justifyContent: 'center' },
  changeText: { fontFamily: fonts.medium, fontSize: 14, color: colors.accent },
  field: { gap: 6 },
  label: { fontFamily: fonts.medium, fontSize: 13, lineHeight: 18, color: colors.ink },
  input: {
    borderRadius: 12,
    paddingHorizontal: 14,
    borderWidth: 1,
    borderColor: colors.border,
    backgroundColor: colors.surface,
    fontFamily: fonts.regular,
    fontSize: 16,
    color: colors.ink,
  },
  description: { minHeight: 96, paddingTop: 12, paddingBottom: 12, textAlignVertical: 'top' },
  count: { alignSelf: 'flex-end', fontFamily: fonts.regular, fontSize: 12, color: colors.muted },
  serviceRow: { minHeight: 52, flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 12 },
  serviceValue: { flexShrink: 1, fontFamily: fonts.regular, fontSize: 14, color: colors.muted },
  bottom: { paddingHorizontal: 24, gap: 12 },
});

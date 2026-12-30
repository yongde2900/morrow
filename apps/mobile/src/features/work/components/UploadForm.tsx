import { useRef, useState, type ReactNode } from 'react';
import { SymbolView } from 'expo-symbols';
import { ActivityIndicator, Keyboard, Pressable, ScrollView, StyleSheet, Text, TextInput, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { ErrorText } from '@/ui/FormField';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { colors, fonts } from '@/ui/theme';

import { tagsMessage } from '../errors';
import { formatWorkPrice } from '../format';
import { pickVideo, type PickedVideo } from '../pickVideo';
import { CoverPicker, defaultCoverTimeMs, type CoverPickerHandle, type CoverVideo } from './CoverPicker';
import { ServicePickerSheet, type PickableService } from './ServicePickerSheet';
import { TagPicker } from './TagPicker';

export type WorkFields = { coverTimeMs: number; description: string; tags: string[]; serviceId?: string };
export type UploadDraft = WorkFields & { video: PickedVideo; draft: boolean };
export type EditInitial = WorkFields & { video: CoverVideo };

type Props = {
  header?: ReactNode; // 表單上方：頁面放返回鍵
  services: PickableService[];
  submitting: boolean;
  error?: string;
  progress?: ReactNode; // 上傳中取代底部的錯誤訊息和發布按鈕
} & (
  | { initial?: undefined; onSubmit: (draft: UploadDraft) => void }
  // 編輯：影片固定是原本那支，不能更換；送出時不帶影片。
  | { initial: EditInitial; onSubmit: (fields: WorkFields) => void }
);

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

// UploadForm 是上傳作品表單（D3 刪減版），也是編輯作品表單（有 initial 時）；只負責畫面和輸入，不呼叫 API。
export function UploadForm(props: Props) {
  const { header, services, submitting, error, progress, initial } = props;
  const [picked, setPicked] = useState<PickedVideo>();
  const video: CoverVideo | undefined = initial?.video ?? picked;
  const [pickError, setPickError] = useState<keyof typeof pickErrors>();
  const [pickCount, setPickCount] = useState(0);
  const [preparing, setPreparing] = useState(false);
  const [coverTimeMs, setCoverTimeMs] = useState(initial?.coverTimeMs ?? 0);
  const coverPicker = useRef<CoverPickerHandle>(null);
  const [description, setDescription] = useState(initial?.description ?? '');
  const [tags, setTags] = useState<string[]>(initial?.tags ?? []);
  const [serviceId, setServiceId] = useState<string | undefined>(initial?.serviceId);
  const [choosingService, setChoosingService] = useState(false);
  const [tagsMissing, setTagsMissing] = useState(false);
  const [videoMissing, setVideoMissing] = useState(false);
  const insets = useSafeAreaInsets();

  const choose = async () => {
    // 選完後 iOS 要先匯出影片，期間顯示準備中；picker 匯出或下載失敗時會 reject。
    setPreparing(true);
    const result = await pickVideo()
      .catch(() => 'unreadable' as const)
      .finally(() => setPreparing(false));
    if (result === 'cancelled') {
      return;
    }
    if (typeof result === 'string') {
      setPickError(result);
      return;
    }
    setPickError(undefined);
    setVideoMissing(false);
    setPicked(result);
    setPickCount((count) => count + 1);
    setCoverTimeMs(defaultCoverTimeMs(result.durationMs));
  };

  const submit = (draft = false) => {
    if (submitting || preparing) {
      return;
    }
    // 沒選影片時先要求影片，不再同時顯示標籤的錯誤。
    setVideoMissing(!video);
    if (!video) {
      setTagsMissing(false);
      return;
    }
    setTagsMissing(tags.length === 0);
    if (tags.length > 0) {
      // 影片還在播就停在當下那一格當封面。
      const cover = coverPicker.current?.stopPlayback() ?? coverTimeMs;
      const fields = { coverTimeMs: cover, description, tags, serviceId };
      if (props.initial) {
        props.onSubmit(fields);
      } else if (picked) {
        props.onSubmit({ ...fields, video: picked, draft });
      }
    }
  };

  const changeDescription = (text: string) => {
    if (text.length <= maxDescription && text.split('\n').length <= maxLines) {
      setDescription(text);
    }
  };

  const service = services.find((item) => item.id === serviceId);

  return (
    <View style={styles.screen}>
      {/* accessible={false}：不要把整個畫面合併成一個無障礙元素。 */}
      <Pressable accessible={false} style={[styles.fill, { paddingTop: insets.top }]} onPress={() => Keyboard.dismiss()}>
        <ScrollView
          style={styles.fill}
          contentContainerStyle={styles.content}
          keyboardShouldPersistTaps="handled"
          keyboardDismissMode="interactive"
          alwaysBounceVertical={false}
          // 系統只把輸入中的欄位捲到鍵盤上方，不會捲到最下面。
          automaticallyAdjustKeyboardInsets>
          {header ? <View style={styles.header}>{header}</View> : null}
          <View style={styles.titleRow}>
            <Text accessibilityRole="header" style={styles.title}>
              {initial ? '編輯作品' : '上傳作品'}
            </Text>
            {video && !initial ? (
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

          <View style={[styles.form, styles.videoForm]}>
            {video ? (
              <>
                <Text style={styles.hint}>拖曳進度條選封面，停在哪一格就用哪一格。</Text>
                {/* key：每次選影片都重新建立，封面回到預設秒數（即使 uri 相同）。 */}
                {/* 準備中只隱藏、不卸載：取消或失敗時，使用者選的封面還在。 */}
                {preparing ? <Preparing /> : null}
                <View style={preparing ? styles.hidden : undefined}>
                  <CoverPicker key={pickCount} ref={coverPicker} video={video} initialMs={initial?.coverTimeMs} disabled={submitting} onChange={setCoverTimeMs} />
                </View>
              </>
            ) : preparing ? (
              <View style={styles.slot}>
                <Preparing />
              </View>
            ) : (
              <Pressable
                accessibilityRole="button"
                accessibilityLabel="新增影片"
                accessibilityState={{ disabled: submitting }}
                accessibilityHint="120 秒以內的直式影片"
                disabled={submitting}
                style={styles.slot}
                onPress={choose}>
                <SymbolView
                  name={{ ios: 'plus', android: 'add' }}
                  size={28}
                  tintColor={colors.muted}
                  accessibilityElementsHidden
                  importantForAccessibility="no"
                />
                <Text style={styles.slotTitle}>新增影片</Text>
                <Text style={[styles.hint, styles.slotHint]}>120 秒以內的直式影片</Text>
              </Pressable>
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
        </ScrollView>
        <View style={[styles.bottom, { paddingBottom: insets.bottom + 32 }]}>
          {progress ?? (
            <>
              <ErrorText alert>{error ?? (videoMissing ? '請先選擇影片' : tagsMissing ? tagsMessage : undefined)}</ErrorText>
              <View style={styles.actions}>
                {initial ? null : (
                  <Pressable
                    accessibilityRole="button"
                    accessibilityState={{ disabled: submitting || preparing }}
                    disabled={submitting || preparing}
                    style={[styles.draftButton, (submitting || preparing) && styles.disabled]}
                    onPress={() => submit(true)}>
                    <Text style={styles.draftText}>存草稿</Text>
                  </Pressable>
                )}
                <View style={styles.primary}>
                  <PrimaryButton label={initial ? '儲存變更' : '發布作品'} disabled={submitting || preparing} onPress={() => submit()} />
                </View>
              </View>
            </>
          )}
        </View>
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
    </View>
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
  hidden: { display: 'none' },
  slot: {
    alignSelf: 'center',
    width: 180,
    aspectRatio: 9 / 16,
    borderRadius: 16,
    borderWidth: 1.5,
    borderStyle: 'dashed',
    borderColor: colors.muted,
    alignItems: 'center',
    justifyContent: 'center',
    gap: 8,
    paddingHorizontal: 12,
  },
  slotTitle: { fontFamily: fonts.medium, fontSize: 16, color: colors.ink },
  preparing: { alignItems: 'center', gap: 12, paddingVertical: 24 },
  slotHint: { textAlign: 'center' },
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
  actions: { flexDirection: 'row', gap: 10 },
  primary: { flex: 2 },
  draftButton: {
    flex: 1,
    height: 52,
    borderRadius: 26,
    borderWidth: 1,
    borderColor: colors.border,
    alignItems: 'center',
    justifyContent: 'center',
  },
  disabled: { opacity: 0.5 },
  draftText: { fontFamily: fonts.medium, fontSize: 15, color: colors.ink },
  bottom: { paddingHorizontal: 24, gap: 12 },
});

import { useState } from 'react';
import { KeyboardAvoidingView, Platform, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import Animated, { SlideInDown } from 'react-native-reanimated';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { ApiError, type ErrorCode } from '@/api/fetcher';
import type { DesignerService } from '@/api/gen/models';
import { ErrorText, FormField } from '@/ui/FormField';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { colors, fonts } from '@/ui/theme';

import { designerErrorMessage } from '../errors';
import { useCreateService, useDeleteService, useUpdateService } from '../hooks/useServiceItems';
import { toServiceInput, validateService, type FieldErrors } from '../validation';

type Props = {
  service?: DesignerService; // 沒有就是新增
  onClose: () => void;
};

// 後端的欄位錯誤要顯示在哪一欄。
const errorFields: Partial<Record<ErrorCode, keyof FieldErrors>> = {
  INVALID_SERVICE_NAME: 'serviceName',
  INVALID_SERVICE_DURATION: 'serviceDuration',
  INVALID_SERVICE_PRICE: 'servicePrice',
};

const startingLabel = '價格會依髮長或狀況增加，顯示為「起」';

// ServiceSheet 是編輯服務（M11）：疊在 M10 上、從底部滑出的面板。
// 不用原生 modal：原生 modal 會蓋住 M8。
export function ServiceSheet({ service, onClose }: Props) {
  const [values, setValues] = useState({
    name: service?.name ?? '',
    duration: service?.durationMinutes?.toString() ?? '',
    price: service?.price.toString() ?? '',
  });
  const [priceIsStarting, setPriceIsStarting] = useState(service?.priceIsStarting ?? false);
  const [localErrors, setLocalErrors] = useState<FieldErrors>({});
  const [confirming, setConfirming] = useState(false);
  const insets = useSafeAreaInsets();
  const create = useCreateService();
  const update = useUpdateService();
  const remove = useDeleteService();
  const save = service ? update : create;

  const pending = save.isPending || remove.isPending;
  const serverField = save.error instanceof ApiError ? errorFields[save.error.code] : undefined;
  const fieldErrors: FieldErrors = serverField ? { [serverField]: designerErrorMessage(save.error) } : localErrors;
  const formError = remove.error ?? (serverField ? null : save.error);

  const submit = () => {
    if (pending) {
      return;
    }
    const errors = validateService(values);
    setLocalErrors(errors);
    save.reset();
    remove.reset();
    if (Object.keys(errors).length > 0) {
      return;
    }
    const data = toServiceInput(values, priceIsStarting);
    if (service) {
      update.mutate({ serviceId: service.id, data }, { onSuccess: onClose });
    } else {
      create.mutate({ data }, { onSuccess: onClose });
    }
  };

  const bind = (name: keyof typeof values) => ({
    value: values[name],
    onChangeText: (value: string) => setValues((current) => ({ ...current, [name]: value })),
  });

  return (
    <KeyboardAvoidingView
      style={[StyleSheet.absoluteFill, styles.overlay, { paddingTop: insets.top + 16 }]}
      behavior={Platform.OS === 'ios' ? 'padding' : undefined}
      accessibilityViewIsModal>
      {/* 點面板外面不關閉，避免輸入到一半不見。 */}
      <View style={[StyleSheet.absoluteFill, styles.backdrop]} />
      <Animated.View entering={SlideInDown.duration(250)} style={styles.sheet}>
        <View style={styles.grabber} />
        <View style={styles.heading}>
          <Text accessibilityRole="header" style={styles.title}>
            {service ? '編輯服務' : '新增服務'}
          </Text>
          <Pressable accessibilityRole="button" accessibilityLabel="關閉" style={styles.close} onPress={onClose}>
            <Text style={styles.closeText}>✕</Text>
          </Pressable>
        </View>
        <ScrollView
          style={styles.scroll}
          contentContainerStyle={[styles.content, { paddingBottom: insets.bottom + 16 }]}
          keyboardShouldPersistTaps="handled"
          alwaysBounceVertical={false}>
          <FormField {...bind('name')} label="服務名稱" error={fieldErrors.serviceName} />
          <FormField {...bind('duration')} label="時間（分鐘，選填）" error={fieldErrors.serviceDuration} keyboardType="number-pad" />
          <FormField {...bind('price')} label="價格（NT$）" error={fieldErrors.servicePrice} keyboardType="number-pad" />
          <Pressable
            accessibilityRole="checkbox"
            accessibilityLabel={startingLabel}
            accessibilityState={{ checked: priceIsStarting }}
            style={styles.checkRow}
            onPress={() => setPriceIsStarting((current) => !current)}>
            <View style={[styles.box, priceIsStarting && styles.boxChecked]}>
              {priceIsStarting ? <View style={styles.tick} /> : null}
            </View>
            <Text style={styles.checkText}>{startingLabel}</Text>
          </Pressable>

          <View style={styles.actions}>
            <ErrorText alert>{formError ? designerErrorMessage(formError) : null}</ErrorText>
            <PrimaryButton label="儲存" disabled={pending} onPress={submit} />
            {service && !confirming ? (
              <Pressable accessibilityRole="button" style={styles.link} onPress={() => setConfirming(true)}>
                <Text style={styles.deleteText}>刪除這個服務</Text>
              </Pressable>
            ) : null}
            {service && confirming ? (
              <View style={styles.confirm}>
                <Text style={styles.checkText}>要刪除這個服務嗎？</Text>
                <View style={styles.confirmButtons}>
                  <Pressable accessibilityRole="button" style={styles.link} onPress={() => setConfirming(false)}>
                    <Text style={styles.cancelText}>取消</Text>
                  </Pressable>
                  <Pressable
                    accessibilityRole="button"
                    accessibilityState={{ disabled: pending }}
                    disabled={pending}
                    style={styles.link}
                    onPress={() => {
                      save.reset();
                      remove.mutate({ serviceId: service.id }, { onSuccess: onClose });
                    }}>
                    <Text style={styles.deleteText}>刪除</Text>
                  </Pressable>
                </View>
              </View>
            ) : null}
          </View>
        </ScrollView>
      </Animated.View>
    </KeyboardAvoidingView>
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
  content: { paddingTop: 16, paddingHorizontal: 24, gap: 16 },
  checkRow: { minHeight: 44, flexDirection: 'row', alignItems: 'center', gap: 10 },
  box: { width: 22, height: 22, borderRadius: 4, borderWidth: 1, borderColor: colors.border, backgroundColor: colors.surface, alignItems: 'center', justifyContent: 'center' },
  boxChecked: { borderColor: colors.accent, backgroundColor: colors.accent },
  tick: { width: 12, height: 7, marginTop: -2, borderLeftWidth: 2, borderBottomWidth: 2, borderColor: colors.onAccent, transform: [{ rotate: '-45deg' }] },
  checkText: { flexShrink: 1, fontFamily: fonts.regular, fontSize: 15, lineHeight: 22, color: colors.ink },
  actions: { marginTop: 8, gap: 8 },
  link: { minHeight: 44, minWidth: 64, alignItems: 'center', justifyContent: 'center' },
  deleteText: { fontFamily: fonts.regular, fontSize: 14, color: colors.error },
  cancelText: { fontFamily: fonts.regular, fontSize: 14, color: colors.ink },
  confirm: { alignItems: 'center' },
  confirmButtons: { flexDirection: 'row', gap: 24 },
});

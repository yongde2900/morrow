import { useEffect } from 'react';
import { Keyboard, StyleSheet, View } from 'react-native';

import { useReconnect } from '../hooks/useReconnect';
import { useServiceStatus } from '../store';
import { ServiceUnavailableScreen } from './ServiceUnavailableScreen';

// ServiceUnavailableOverlay 在服務無法使用時用 M8 蓋住整個 App；底下的頁面不卸載，輸入的內容保留。
export function ServiceUnavailableOverlay() {
  const status = useServiceStatus((s) => s.status);
  return status === 'unavailable' ? <Overlay /> : null;
}

function Overlay() {
  useReconnect();

  useEffect(() => {
    Keyboard.dismiss();
  }, []);

  return (
    <View style={StyleSheet.absoluteFill} accessibilityViewIsModal>
      <ServiceUnavailableScreen />
    </View>
  );
}

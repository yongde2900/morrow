import { useEffect, useRef, useState } from 'react';
import { Keyboard, type ScrollViewInstance } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

// useKeyboardAwareScroll 給「可捲動的表單＋固定在底部的按鈕」用。
// 鍵盤開著時，小螢幕放不下整張表單；捲到底讓最後的欄位和錯誤訊息留在按鈕上方。
// 內容放得下時 scrollToEnd 不會移動。
export function useKeyboardAwareScroll() {
  const [keyboardVisible, setKeyboardVisible] = useState(false);
  const scrollRef = useRef<ScrollViewInstance>(null);
  const insets = useSafeAreaInsets();

  const scrollToEnd = (animated: boolean) => scrollRef.current?.scrollToEnd({ animated });

  useEffect(() => {
    const subscriptions = [
      Keyboard.addListener('keyboardWillShow', () => setKeyboardVisible(true)),
      Keyboard.addListener('keyboardWillHide', () => setKeyboardVisible(false)),
      // 等鍵盤動畫結束、ScrollView 高度定下來之後才捲，否則會用舊的高度計算。
      Keyboard.addListener('keyboardDidShow', () => scrollToEnd(true)),
    ];
    return () => subscriptions.forEach((subscription) => subscription.remove());
  }, []);

  return {
    scrollRef,
    keyboardVisible,
    // 鍵盤蓋住 home indicator 時，不用再留下方安全區域。
    bottomPadding: keyboardVisible ? 32 : insets.bottom + 32,
    onContentSizeChange: () => {
      if (keyboardVisible) {
        scrollToEnd(false);
      }
    },
  };
}

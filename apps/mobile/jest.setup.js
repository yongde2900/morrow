// 手勢和動畫在 Jest 裡跑各套件的測試版本（resolver 見 package.json 的 jest.resolver）。
require('react-native-gesture-handler/jestSetup');
jest.mock('react-native-worklets', () => require('react-native-worklets/src/mock'));
require('react-native-reanimated').setUpTests();

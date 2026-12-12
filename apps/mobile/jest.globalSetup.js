// 日期依裝置時區顯示；測試固定在台北。要在 worker 啟動前設定，在測試檔裡改 process.env.TZ 不會生效。
module.exports = () => {
  process.env.TZ = 'Asia/Taipei';
};

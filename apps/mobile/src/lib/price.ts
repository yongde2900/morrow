// 不用 toLocaleString：千分位固定用逗號，不跟著裝置地區變。
export const formatPrice = (price: number, isStarting: boolean): string =>
  `NT$ ${String(price).replace(/\B(?=(\d{3})+$)/g, ',')}${isStarting ? ' 起' : ''}`;

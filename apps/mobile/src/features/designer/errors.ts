import { ApiError, ServiceUnavailableError } from '@/api/fetcher';

import { fieldMessages, tooManyServicesMessage } from './validation';

const messages: Record<string, string> = {
  INVALID_DISPLAY_NAME: fieldMessages.displayName,
  INVALID_SHOP_NAME: fieldMessages.shopName,
  INVALID_INSTAGRAM: fieldMessages.instagram,
  INVALID_SKILLS: fieldMessages.skills,
  INVALID_LINE_ID: fieldMessages.lineId,
  INVALID_PHONE: fieldMessages.phone,
  INVALID_BOOKING_URL: fieldMessages.bookingUrl,
  INVALID_SERVICE_NAME: fieldMessages.serviceName,
  INVALID_SERVICE_DURATION: fieldMessages.serviceDuration,
  INVALID_SERVICE_PRICE: fieldMessages.servicePrice,
  TOO_MANY_SERVICES: tooManyServicesMessage,
  APPLICATION_PENDING: '你已經有一筆申請在審核中',
  ALREADY_DESIGNER: '你已經是設計師了',
};

// designerErrorMessage 依後端的 code 回傳中文訊息，不使用後端的 title。
export const designerErrorMessage = (error: unknown): string => {
  if (error instanceof ServiceUnavailableError) {
    return '連線中斷，請再試一次';
  }
  if (error instanceof ApiError) {
    return messages[error.code] ?? '發生錯誤，請稍後再試';
  }
  return '發生錯誤，請稍後再試';
};

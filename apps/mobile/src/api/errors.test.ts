import { errorMessage } from './errors';
import { ApiError, ServiceUnavailableError } from './fetcher';

const messages = { EMAIL_TAKEN: '這個 Email 已經註冊過了' };

describe('errorMessage', () => {
  it('uses the message for the code instead of the backend title', () => {
    expect(errorMessage(new ApiError(409, 'EMAIL_TAKEN', 'backend title'), messages)).toBe('這個 Email 已經註冊過了');
  });

  it('falls back to a generic message for a code without a message', () => {
    expect(errorMessage(new ApiError(500, 'INTERNAL', 'stack trace here'), messages)).toBe('發生錯誤，請稍後再試');
  });

  it('treats anything that is not an ApiError as a connection problem', () => {
    expect(errorMessage(new ServiceUnavailableError(), messages)).toBe('連線中斷，請再試一次');
    expect(errorMessage(new TypeError('Network request failed'), messages)).toBe('連線中斷，請再試一次');
  });
});

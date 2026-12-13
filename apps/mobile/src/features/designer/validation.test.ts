import { validateApplication, validateContact, validateService } from './validation';

const valid = { displayName: 'Amy', shopName: 'Mori Hair', instagram: 'amy', skills: ['hair' as const] };

describe('validateApplication', () => {
  it('accepts values at the limits, with spaces, @ and capitals in instagram', () => {
    expect(
      validateApplication({ displayName: '美'.repeat(30), shopName: '店'.repeat(50), instagram: '  @Amy.Hair ', skills: ['hair'] }),
    ).toEqual({});
  });

  it('reports every invalid field', () => {
    expect(validateApplication({ displayName: ' ', shopName: '', instagram: '@@amy', skills: [] })).toEqual({
      displayName: '請填寫 1 到 30 個字的姓名或稱呼',
      shopName: '請填寫 1 到 50 個字的店名',
      instagram: 'Instagram 帳號只能有英文、數字、底線和句點，最多 30 個字',
      skills: '請至少選一個擅長項目',
    });
  });

  it('rejects values over the limits', () => {
    expect(validateApplication({ ...valid, displayName: '美'.repeat(31) }).displayName).toBeDefined();
    expect(validateApplication({ ...valid, shopName: '店'.repeat(51) }).shopName).toBeDefined();
    expect(validateApplication({ ...valid, instagram: 'a'.repeat(31) }).instagram).toBeDefined();
  });

  it('counts characters, not UTF-16 code units', () => {
    expect(validateApplication({ ...valid, displayName: '💅'.repeat(30) })).toEqual({});
  });

  it('accepts all five skills', () => {
    expect(validateApplication({ ...valid, skills: ['hair', 'nail', 'lash', 'brow', 'makeup'] })).toEqual({});
  });
});

describe('validateContact', () => {
  it('accepts an empty form', () => {
    expect(validateContact({ lineId: '', instagram: '', phone: '  ', bookingUrl: '' })).toEqual({});
  });

  it('accepts what the server normalizes', () => {
    expect(
      validateContact({
        lineId: ' @Amber.Mori\u200b ',
        instagram: '@Amber.Mori',
        phone: '+886 912-345-678',
        bookingUrl: ' https://example.com:8443/book?d=1 ',
      }),
    ).toEqual({});
  });

  it('reports every invalid field', () => {
    expect(validateContact({ lineId: 'abc', instagram: 'a b', phone: '1234567', bookingUrl: 'http://x.com' })).toEqual({
      lineId: 'LINE ID 格式不正確',
      instagram: 'Instagram 帳號只能有英文、數字、底線和句點，最多 30 個字',
      phone: '電話格式不正確',
      bookingUrl: '請輸入 https:// 開頭的網址',
    });
  });

  it.each(['https://', 'https:///book', 'https://:443', 'https://user@example.com', `https://example.com/${'a'.repeat(481)}`])(
    'rejects the booking URL %s',
    (bookingUrl) => {
      expect(validateContact({ bookingUrl }).bookingUrl).toBeDefined();
    },
  );

  it('rejects control characters inside a value', () => {
    expect(validateContact({ bookingUrl: 'https://example.com/a\tb' }).bookingUrl).toBeDefined();
  });
});

describe('validateService', () => {
  const valid = { name: '剪髮', duration: '', price: '800' };

  it.each([
    [{}, {}],
    [{ name: '字'.repeat(40), duration: '5', price: '0' }, {}],
    [{ duration: ' 600 ', price: '1000000' }, {}],
    [{ name: ' \u200b ' }, { serviceName: '服務名稱需要 1 到 40 個字' }],
    [{ name: '字'.repeat(41) }, { serviceName: '服務名稱需要 1 到 40 個字' }],
    [{ name: 'a\nb' }, { serviceName: '服務名稱需要 1 到 40 個字' }],
    [{ duration: '4' }, { serviceDuration: '時間需要 5 到 600 分鐘' }],
    [{ duration: '601' }, { serviceDuration: '時間需要 5 到 600 分鐘' }],
    [{ duration: '1.5' }, { serviceDuration: '時間需要 5 到 600 分鐘' }],
    [{ price: '' }, { servicePrice: '價格需要 0 到 1,000,000' }],
    [{ price: '1000001' }, { servicePrice: '價格需要 0 到 1,000,000' }],
    [{ price: '1,200' }, { servicePrice: '價格需要 0 到 1,000,000' }],
  ])('checks %j', (input, errors) => {
    expect(validateService({ ...valid, ...input })).toEqual(errors);
  });
});

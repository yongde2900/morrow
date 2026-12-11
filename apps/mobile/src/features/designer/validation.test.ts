import { validateApplication } from './validation';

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

import { WorkFailureReason } from '@/api/gen/models';

import { failureReasonText, formatWorkPrice } from './format';

describe('failureReasonText', () => {
  it.each(Object.values(WorkFailureReason))('has text for %s', (reason) => {
    expect(failureReasonText(reason)).not.toBe('');
  });

  it('explains a landscape video', () => {
    expect(failureReasonText('not_vertical')).toBe('影片不是直式的');
  });
});

describe('formatWorkPrice', () => {
  it('matches the designer page format', () => {
    expect(formatWorkPrice(3200, true)).toBe('NT$ 3,200 起');
    expect(formatWorkPrice(800, false)).toBe('NT$ 800');
  });
});

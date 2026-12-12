import { fetcher } from '@/api/fetcher';

import { initServiceStatus, useServiceStatus } from './store';

describe('service status store', () => {
  beforeEach(() => {
    useServiceStatus.setState({ status: 'available' });
  });

  it('becomes unavailable when a request cannot reach the server', async () => {
    global.fetch = jest.fn().mockRejectedValue(new TypeError('Network request failed'));
    initServiceStatus();

    await expect(fetcher('/v1/me')).rejects.toThrow('service unavailable');

    expect(useServiceStatus.getState().status).toBe('unavailable');
  });

  it('becomes available again', () => {
    useServiceStatus.getState().markUnavailable();
    useServiceStatus.getState().markAvailable();
    expect(useServiceStatus.getState().status).toBe('available');
  });

  it('stays unavailable when marked twice', () => {
    useServiceStatus.getState().markUnavailable();
    useServiceStatus.getState().markUnavailable();
    expect(useServiceStatus.getState().status).toBe('unavailable');
  });
});

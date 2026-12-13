/**
 * Regression tests for the admin missing-items page.
 *
 * The request wrapper speaks `query`/`body`, not axios-style
 * `params`/`data`. Passing the latter silently dropped:
 *  1. the library filter on GET /admin/media/missing, and
 *  2. the library_id scope on DELETE /admin/media/missing — turning a
 *     per-library cleanup into deleting every library's missing items.
 */
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { mount, flushPromises } from '@vue/test-utils';

const mockGet = vi.fn();
const mockDelete = vi.fn();
const mockConfirm = vi.fn();

vi.mock('@/api/request', () => ({
  authRequest: {
    get: (...args: unknown[]) => mockGet(...args),
    delete: (...args: unknown[]) => mockDelete(...args),
  },
  apiRequest: { get: vi.fn(), post: vi.fn() },
}));

vi.mock('@/composables/useNotifications', () => ({
  useNotifications: () => ({
    confirmDialog: (...args: unknown[]) => mockConfirm(...args),
    notifyError: vi.fn(),
    notifySuccess: vi.fn(),
  }),
}));

import i18n from '@/plugins/i18n';
import MissingView from '@/views/admin/MissingView.vue';

interface MissingCallOptions {
  query?: Record<string, string>;
  body?: Record<string, string>;
  [key: string]: unknown;
}

const missingCalls: Array<{ url: string; options: MissingCallOptions }> = [];

function envelope(payload: unknown) {
  return { data: { code: 0, message: 'ok', data: payload }, status: 200, statusText: 'OK' };
}

beforeEach(() => {
  mockGet.mockReset();
  mockDelete.mockReset();
  mockConfirm.mockReset();
  missingCalls.length = 0;
  mockConfirm.mockResolvedValue(true);
  mockDelete.mockResolvedValue(envelope({ deleted_count: 1 }));
  mockGet.mockImplementation((url: string, options?: MissingCallOptions) => {
    if (url === '/admin/libraries') {
      return Promise.resolve(
        envelope([
          { id: 'lib-1', name: 'Movies' },
          { id: 'lib-2', name: 'Shows' },
        ])
      );
    }
    if (url === '/admin/media/missing') {
      missingCalls.push({ url, options: options ?? {} });
      return Promise.resolve(
        envelope({
          items: [
            {
              id: 'miss-1',
              type: 'movie',
              title: 'Missing Movie',
              file_path: '/media/miss.mkv',
              library_id: 'lib-1',
            },
          ],
          total: 1,
        })
      );
    }
    return Promise.reject(new Error(`unexpected GET ${url}`));
  });
});

async function mountView() {
  const wrapper = mount(MissingView, { global: { plugins: [i18n] } });
  await flushPromises();
  await flushPromises();
  return wrapper;
}

describe('admin missing-items page', () => {
  it('sends the library filter as `query`, not `params`', async () => {
    const wrapper = await mountView();

    expect(missingCalls.length).toBeGreaterThan(0);
    expect(missingCalls[0].options).not.toHaveProperty('params');
    expect(missingCalls[0].options.query).toEqual({});

    await wrapper.find('select').setValue('lib-1');
    await flushPromises();

    const last = missingCalls[missingCalls.length - 1];
    expect(last.options.query).toEqual({ library_id: 'lib-1' });
    expect(last.options).not.toHaveProperty('params');

    wrapper.unmount();
  });

  it('sends the delete scope as `body`, not axios-style `data`', async () => {
    const wrapper = await mountView();

    await wrapper.find('select').setValue('lib-1');
    await flushPromises();

    await wrapper.find('.danger-btn').trigger('click');
    await flushPromises();
    await flushPromises();

    expect(mockDelete).toHaveBeenCalledTimes(1);
    const [url, options] = mockDelete.mock.calls[0] as [string, MissingCallOptions];
    expect(url).toBe('/admin/media/missing');
    expect(options.body).toEqual({ library_id: 'lib-1' });
    expect(options).not.toHaveProperty('data');

    wrapper.unmount();
  });
});

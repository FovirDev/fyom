/**
 * Regression tests for the admin media page.
 *
 * Locks three consumer-visible behaviours that were broken:
 *  1. List parameters must go out as `query` — the request wrapper drops
 *     axios-style `params`, which silently disabled search, filters, and
 *     pagination (every fetch returned page 1 unfiltered).
 *  2. Episodes render with an episode label (never "Movie") and nested
 *     episodes appear only when their show is expanded.
 *  3. Deleting the sole row of a later page steps back to the previous
 *     page instead of stranding the admin on an empty page.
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
import MediaView from '@/views/admin/MediaView.vue';

interface ItemOverrides {
  id: string;
  type: string;
  title: string;
  [key: string]: unknown;
}

interface TestMediaItem {
  id: string;
  type: string;
  title: string;
  year: number;
  library_id: string;
  provider_id: string;
  status: string;
  created_at: string;
  episode_count: number;
  episodes: TestMediaItem[];
  [key: string]: unknown;
}

function makeItem(overrides: ItemOverrides): TestMediaItem {
  return {
    year: 2024,
    library_id: 'lib-1',
    provider_id: 'local',
    status: 'available',
    created_at: '2024-01-01T00:00:00Z',
    episode_count: 0,
    episodes: [],
    ...overrides,
  };
}

function envelope(payload: unknown) {
  return { data: { code: 0, message: 'ok', data: payload }, status: 200, statusText: 'OK' };
}

type MediaPayload = {
  items: TestMediaItem[];
  total: number;
  page: number;
  limit: number;
  total_pages: number;
};

let mediaPayload: (query: Record<string, unknown>) => MediaPayload;
const mediaCalls: Array<{ url: string; options: { query?: Record<string, unknown> } }> = [];

beforeEach(() => {
  mockGet.mockReset();
  mockDelete.mockReset();
  mockConfirm.mockReset();
  mediaCalls.length = 0;
  mockConfirm.mockResolvedValue(true);
  mockDelete.mockResolvedValue({ data: null, status: 204, statusText: 'No Content' });
  mediaPayload = ({ page }) => ({
    items: [makeItem({ id: 'movie-1', type: 'movie', title: 'Some Movie' })],
    total: 1,
    page: Number(page ?? 1),
    limit: 20,
    total_pages: 1,
  });
  mockGet.mockImplementation((url: string, options?: { query?: Record<string, unknown> }) => {
    if (url === '/admin/media') {
      mediaCalls.push({ url, options: options ?? {} });
      return Promise.resolve(envelope(mediaPayload(options?.query ?? {})));
    }
    if (url === '/admin/libraries') {
      return Promise.resolve(envelope([{ id: 'lib-1', name: 'Movies' }]));
    }
    if (url === '/admin/providers') {
      return Promise.resolve(envelope([{ id: 'local', display_name: 'Local Files' }]));
    }
    return Promise.reject(new Error(`unexpected GET ${url}`));
  });
});

async function mountView() {
  const wrapper = mount(MediaView, { global: { plugins: [i18n] } });
  await flushPromises();
  return wrapper;
}

describe('admin media page', () => {
  it('sends page, limit, sort, and filters as request `query`, not `params`', async () => {
    const wrapper = await mountView();

    expect(mediaCalls.length).toBeGreaterThan(0);
    const first = mediaCalls[0];
    expect(first.options.query).toMatchObject({ page: 1, limit: 20, sort: 'created_desc' });
    expect(first.options).not.toHaveProperty('params');

    await wrapper.find('#admin-media-type').setValue('movie');
    await flushPromises();

    const last = mediaCalls[mediaCalls.length - 1];
    expect(last.options.query).toMatchObject({ page: 1, type: 'movie' });

    wrapper.unmount();
  });

  it('labels episodes as episodes and reveals nested episodes on expand', async () => {
    mediaPayload = ({ page }) => ({
      items: [
        makeItem({
          id: 'show-1',
          type: 'show',
          title: 'Grouped Show',
          episode_count: 1,
          episodes: [
            makeItem({
              id: 'ep-1',
              type: 'episode',
              title: 'Pilot',
              parent_id: 'show-1',
              season: 1,
              episode: 1,
            }),
          ],
        }),
        makeItem({
          id: 'ep-orphan',
          type: 'episode',
          title: 'Orphan Episode',
          parent_id: 'missing-show',
          parent_title: 'Missing Show',
        }),
      ],
      total: 2,
      page: Number(page ?? 1),
      limit: 20,
      total_pages: 1,
    });

    const wrapper = await mountView();
    const text = wrapper.text();
    expect(text).toContain('Show');
    expect(text).toContain('Episode');
    expect(text).toContain('Orphan Episode');
    expect(text).not.toContain('Pilot');

    const expand = wrapper
      .findAll('button')
      .find((b) => b.attributes('aria-expanded') !== undefined);
    expect(expand).toBeDefined();
    await expand!.trigger('click');
    await flushPromises();

    expect(wrapper.text()).toContain('Pilot');
    expect(wrapper.text()).toContain('1x01');

    wrapper.unmount();
  });

  it('steps back a page after deleting the sole row of page 2', async () => {
    mediaPayload = ({ page }) =>
      Number(page) === 2
        ? {
            items: [makeItem({ id: 'sole-movie', type: 'movie', title: 'Last Movie' })],
            total: 21,
            page: 2,
            limit: 20,
            total_pages: 2,
          }
        : {
            items: [makeItem({ id: 'first-movie', type: 'movie', title: 'First Movie' })],
            total: 21,
            page: 1,
            limit: 20,
            total_pages: 2,
          };

    const wrapper = await mountView();

    const next = wrapper.findAll('button').find((b) => b.text().includes('Next'));
    expect(next).toBeDefined();
    await next!.trigger('click');
    await flushPromises();
    expect(mediaCalls[mediaCalls.length - 1].options.query).toMatchObject({ page: 2 });
    expect(wrapper.text()).toContain('Last Movie');

    const deleteBtn = wrapper.findAll('.delete-btn')[0];
    await deleteBtn.trigger('click');
    await flushPromises();
    await flushPromises();

    expect(mockDelete).toHaveBeenCalledWith('/admin/media/sole-movie');
    expect(mediaCalls[mediaCalls.length - 1].options.query).toMatchObject({ page: 1 });
    expect(wrapper.text()).toContain('First Movie');

    wrapper.unmount();
  });
});

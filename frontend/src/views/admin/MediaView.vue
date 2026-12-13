<template>
  <div class="admin-page">
    <div class="page-header">
      <div>
        <h1>{{ $t('admin.media.title') }}</h1>
        <p class="page-subtitle">{{ $t('admin.media.subtitle') }}</p>
      </div>
      <button class="ghost-btn" :disabled="loading || deletingId !== ''" @click="fetchItems">
        {{ $t('common.refresh') }}
      </button>
    </div>

    <div class="toolbar" role="search">
      <div class="search-wrap">
        <label class="sr-only" for="admin-media-search">{{ $t('common.search') }}</label>
        <input
          id="admin-media-search"
          v-model="searchQuery"
          type="search"
          :placeholder="$t('admin.media.searchPlaceholder')"
          class="search-input"
          :disabled="deletingId !== ''"
        />
        <button
          v-if="searchQuery"
          type="button"
          class="clear-btn"
          :aria-label="$t('admin.media.clearSearch')"
          :disabled="deletingId !== ''"
          @click="clearSearch"
        >
          &times;
        </button>
      </div>
      <label class="sr-only" for="admin-media-type">{{ $t('common.type') }}</label>
      <select
        id="admin-media-type"
        v-model="typeFilter"
        class="filter-select"
        :disabled="deletingId !== ''"
      >
        <option value="">{{ $t('admin.media.allTypes') }}</option>
        <option value="movie">{{ $t('admin.media.movies') }}</option>
        <option value="show">{{ $t('admin.media.shows') }}</option>
        <option value="episode">{{ $t('admin.media.episodes') }}</option>
      </select>
      <label class="sr-only" for="admin-media-library">{{ $t('admin.media.library') }}</label>
      <select
        id="admin-media-library"
        v-model="libraryFilter"
        class="filter-select"
        :disabled="deletingId !== ''"
      >
        <option value="">{{ $t('admin.media.allLibraries') }}</option>
        <option v-for="lib in libraries" :key="lib.id" :value="lib.id">{{ lib.name }}</option>
      </select>
      <label class="sr-only" for="admin-media-sort">{{ $t('admin.media.sort') }}</label>
      <select
        id="admin-media-sort"
        v-model="sort"
        class="filter-select"
        :disabled="deletingId !== ''"
      >
        <option value="created_desc">{{ $t('admin.media.sortNewest') }}</option>
        <option value="created_asc">{{ $t('admin.media.sortOldest') }}</option>
        <option value="title_asc">{{ $t('admin.media.sortTitleAsc') }}</option>
        <option value="title_desc">{{ $t('admin.media.sortTitleDesc') }}</option>
      </select>
      <label class="sr-only" for="admin-media-page-size">{{ $t('admin.media.perPage') }}</label>
      <select
        id="admin-media-page-size"
        v-model.number="pageSize"
        class="filter-select"
        :disabled="deletingId !== ''"
      >
        <option :value="20">20</option>
        <option :value="50">50</option>
        <option :value="100">100</option>
      </select>
    </div>

    <div v-if="error" class="error-banner" role="alert">
      <span>{{ error }}</span>
      <button class="ghost-btn" @click="fetchItems">{{ $t('common.retry') }}</button>
    </div>

    <p v-if="total > 0" class="result-info" aria-live="polite">
      {{ formatNumber(total) }} {{ $t('admin.media.itemsCount') }}
    </p>

    <div v-if="items.length > 0" class="table-wrap" :aria-busy="loading">
      <table class="media-table">
        <thead>
          <tr>
            <th class="col-exp">
              <span class="sr-only">{{ $t('admin.media.expandEpisodesLabel') }}</span>
            </th>
            <th>{{ $t('common.type') }}</th>
            <th>{{ $t('admin.media.colTitle') }}</th>
            <th>{{ $t('admin.media.year') }}</th>
            <th>{{ $t('admin.media.library') }}</th>
            <th>{{ $t('admin.media.provider') }}</th>
            <th>{{ $t('common.status') }}</th>
            <th>{{ $t('common.date') }}</th>
            <th>{{ $t('common.actions') }}</th>
          </tr>
        </thead>
        <tbody>
          <template v-for="item in items" :key="item.id">
            <tr class="media-row" :class="{ 'show-row': item.type === 'show' }">
              <td class="exp-cell">
                <button
                  v-if="item.type === 'show'"
                  type="button"
                  class="expand-btn"
                  :aria-expanded="expandedShows.has(item.id)"
                  :aria-label="toggleLabel(item)"
                  :disabled="item.episodes.length === 0"
                  @click="toggleShow(item.id)"
                >
                  {{ expandedShows.has(item.id) ? '▼' : '▶' }}
                </button>
              </td>
              <td>
                <span class="item-type" :class="item.type">{{ typeLabel(item.type) }}</span>
              </td>
              <td class="title-cell">
                <span class="item-title" :title="item.title">{{ item.title }}</span>
                <span v-if="item.type === 'show'" class="ep-count">
                  {{ item.episode_count }} {{ $t('admin.media.episodeAbbr') }}
                </span>
                <span v-if="item.type === 'episode' && item.parent_title" class="parent-title">
                  {{ item.parent_title }}
                </span>
              </td>
              <td class="muted-cell">{{ item.year || '—' }}</td>
              <td class="muted-cell" :title="item.library_id">
                {{ libraryName(item.library_id) }}
              </td>
              <td class="muted-cell" :title="item.provider_id">
                {{ providerName(item.provider_id) }}
              </td>
              <td>
                <span v-if="item.status" class="status-badge" :class="item.status">
                  {{ statusLabel(item.status) }}
                </span>
                <span v-else class="muted-cell">—</span>
              </td>
              <td class="muted-cell">{{ formatDate(item.created_at) }}</td>
              <td>
                <button
                  type="button"
                  class="delete-btn"
                  :disabled="deletingId !== ''"
                  @click="deleteItem(item)"
                >
                  {{ deletingId === item.id ? $t('admin.media.deleting') : $t('common.delete') }}
                </button>
              </td>
            </tr>
            <template v-if="item.type === 'show' && expandedShows.has(item.id)">
              <tr v-for="ep in item.episodes" :key="ep.id" class="media-row ep-row">
                <td class="exp-cell"></td>
                <td>
                  <span class="item-type episode">{{ typeLabel('episode') }}</span>
                </td>
                <td class="title-cell">
                  <span class="ep-number">{{ formatEpisodeCode(ep) }}</span>
                  <span class="item-title ep-title" :title="ep.title">{{ ep.title }}</span>
                </td>
                <td class="muted-cell">{{ ep.year || '—' }}</td>
                <td class="muted-cell" :title="ep.library_id">{{ libraryName(ep.library_id) }}</td>
                <td class="muted-cell" :title="ep.provider_id">
                  {{ providerName(ep.provider_id) }}
                </td>
                <td>
                  <span v-if="ep.status" class="status-badge" :class="ep.status">
                    {{ statusLabel(ep.status) }}
                  </span>
                  <span v-else class="muted-cell">—</span>
                </td>
                <td class="muted-cell">{{ formatDate(ep.created_at) }}</td>
                <td>
                  <button
                    type="button"
                    class="delete-btn"
                    :disabled="deletingId !== ''"
                    @click="deleteItem(ep)"
                  >
                    {{ deletingId === ep.id ? $t('admin.media.deleting') : $t('common.delete') }}
                  </button>
                </td>
              </tr>
            </template>
          </template>
        </tbody>
      </table>
    </div>

    <p v-else-if="loading" class="loading" aria-live="polite">{{ $t('common.loading') }}</p>
    <div v-else-if="!error" class="empty">
      <p>{{ $t('admin.media.noItems') }}</p>
      <button v-if="hasActiveFilters" type="button" class="ghost-btn" @click="resetFilters">
        {{ $t('admin.media.clearFilters') }}
      </button>
    </div>

    <nav v-if="totalPages > 1" class="pagination" :aria-label="$t('admin.media.page', { n: page })">
      <button :disabled="page <= 1 || loading" @click="page--">
        &larr; {{ $t('common.previous') }}
      </button>
      <span class="page-info">{{ $t('admin.media.pageOf', { n: page, total: totalPages }) }}</span>
      <button :disabled="page >= totalPages || loading" @click="page++">
        {{ $t('common.next') }} &rarr;
      </button>
    </nav>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onBeforeUnmount, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { authRequest } from '@/api/request';
import { getSafeApiErrorMessage, isUnauthorizedOrForbidden } from '@/lib/api/errors';
import { useNotifications } from '@/composables/useNotifications';
import { useLocaleFormat } from '@/composables/useLocaleFormat';
import type { ApiEnvelope } from '@/api/types';

const { t } = useI18n();
const { confirmDialog, notifyError, notifySuccess } = useNotifications();
const { formatDate: formatDateForLocale, formatNumber } = useLocaleFormat();

/* =========================
   Types
   ========================= */

interface AdminItem {
  id: string;
  type: string;
  title: string;
  year?: number;
  library_id: string;
  provider_id: string;
  status?: string;
  created_at: string;
  parent_id?: string;
  parent_title?: string;
  season?: number;
  episode?: number;
  episode_count: number;
  episodes: AdminItem[];
}

interface MediaResponse {
  items: AdminItem[];
  total: number;
  page: number;
  limit: number;
  total_pages: number;
}

interface Library {
  id: string;
  name: string;
}

interface Provider {
  id: string;
  display_name: string;
}

/* =========================
   State
   ========================= */

const items = ref<AdminItem[]>([]);
const total = ref(0);
const serverTotalPages = ref(0);
const page = ref(1);
const pageSize = ref(20);

const loading = ref(true);
const error = ref('');
const deletingId = ref('');

const searchQuery = ref('');
const appliedQuery = ref('');
const typeFilter = ref('');
const libraryFilter = ref('');
const sort = ref('created_desc');

const libraries = ref<Library[]>([]);
const providers = ref<Provider[]>([]);
const expandedShows = ref(new Set<string>());

let searchDebounce: number | null = null;
let abortController: AbortController | null = null;
let fetchSeq = 0;

/* =========================
   Derived
   ========================= */

const totalPages = computed(
  () => serverTotalPages.value || Math.ceil(total.value / pageSize.value)
);

const hasActiveFilters = computed(
  () =>
    appliedQuery.value !== '' ||
    searchQuery.value !== '' ||
    typeFilter.value !== '' ||
    libraryFilter.value !== '' ||
    sort.value !== 'created_desc' ||
    pageSize.value !== 20
);

const libraryNames = computed(() => new Map(libraries.value.map((lib) => [lib.id, lib.name])));
const providerNames = computed(
  () => new Map(providers.value.map((p) => [p.id, p.display_name || p.id]))
);

/* =========================
   Data Loading
   ========================= */

// Library/provider names are display-only enrichment: a failure here
// must not blank the media list, so names fall back to raw IDs.
async function loadTaxonomy(): Promise<void> {
  const [libs, provs] = await Promise.allSettled([
    authRequest.get<ApiEnvelope<Library[]>>('/admin/libraries'),
    authRequest.get<ApiEnvelope<Provider[]>>('/admin/providers'),
  ]);
  if (libs.status === 'fulfilled') {
    libraries.value = Array.isArray(libs.value.data.data) ? libs.value.data.data : [];
  } else if (!isUnauthorizedOrForbidden(libs.reason)) {
    console.error('[media] loadLibraries failed', libs.reason);
  }
  if (provs.status === 'fulfilled') {
    providers.value = Array.isArray(provs.value.data.data) ? provs.value.data.data : [];
  } else if (!isUnauthorizedOrForbidden(provs.reason)) {
    console.error('[media] loadProviders failed', provs.reason);
  }
}

async function fetchItems(): Promise<void> {
  abortController?.abort();
  const controller = new AbortController();
  abortController = controller;
  const seq = ++fetchSeq;

  loading.value = true;
  error.value = '';

  try {
    // authRequest speaks `query`, not axios-style `params`: passing
    // `params` here silently dropped every filter/page argument.
    const query: Record<string, string | number> = {
      page: page.value,
      limit: pageSize.value,
      sort: sort.value,
    };
    if (appliedQuery.value) query.q = appliedQuery.value;
    if (typeFilter.value) query.type = typeFilter.value;
    if (libraryFilter.value) query.library_id = libraryFilter.value;

    const res = await authRequest.get<ApiEnvelope<MediaResponse>>('/admin/media', {
      query,
      signal: controller.signal,
    });
    if (seq !== fetchSeq) return;

    items.value = res.data.data?.items ?? [];
    total.value = res.data.data?.total ?? 0;
    serverTotalPages.value = res.data.data?.total_pages ?? 0;

    const onPage = new Set<string>();
    for (const item of items.value) {
      onPage.add(item.id);
      for (const ep of item.episodes ?? []) onPage.add(ep.id);
    }
    expandedShows.value = new Set([...expandedShows.value].filter((id) => onPage.has(id)));
  } catch (err: unknown) {
    if (seq !== fetchSeq || controller.signal.aborted) return;
    if (isUnauthorizedOrForbidden(err)) return;
    console.error('[media] fetchItems failed', err);
    error.value = getSafeApiErrorMessage(err, 'admin.media.loadFailed');
    items.value = [];
    total.value = 0;
    serverTotalPages.value = 0;
  } finally {
    if (seq === fetchSeq) loading.value = false;
  }
}

/* =========================
   Watchers — single fetch path.
   Filter changes reset to page 1; when page is already 1 they fetch
   directly, otherwise the page watcher performs the fetch with the
   new filters. Template handlers must not also call fetchItems.
   ========================= */

watch(searchQuery, (value) => {
  if (searchDebounce) window.clearTimeout(searchDebounce);
  searchDebounce = window.setTimeout(() => {
    appliedQuery.value = value.trim();
  }, 300);
});

watch([appliedQuery, typeFilter, libraryFilter, sort, pageSize], () => {
  if (page.value !== 1) {
    page.value = 1;
  } else {
    void fetchItems();
  }
});

watch(page, () => {
  void fetchItems();
});

/* =========================
   Actions
   ========================= */

function clearSearch(): void {
  searchQuery.value = '';
  appliedQuery.value = '';
}

function resetFilters(): void {
  clearSearch();
  typeFilter.value = '';
  libraryFilter.value = '';
  sort.value = 'created_desc';
  pageSize.value = 20;
  if (page.value !== 1) {
    page.value = 1;
  } else {
    void fetchItems();
  }
}

function toggleShow(id: string): void {
  const next = new Set(expandedShows.value);
  if (next.has(id)) next.delete(id);
  else next.add(id);
  expandedShows.value = next;
}

function toggleLabel(item: AdminItem): string {
  return expandedShows.value.has(item.id)
    ? t('admin.media.collapseEpisodes', { title: item.title })
    : t('admin.media.expandEpisodes', { title: item.title });
}

async function deleteItem(item: AdminItem): Promise<void> {
  if (deletingId.value) return;

  const episodeTotal = item.episodes?.length ?? item.episode_count ?? 0;
  const label =
    item.type === 'show' && episodeTotal > 0
      ? t('admin.media.confirmDeleteWithEpisodes', { title: item.title, n: episodeTotal })
      : t('admin.media.confirmDeleteSingle', { title: item.title });

  if (!(await confirmDialog(t('admin.media.confirmDelete', { label })))) return;

  deletingId.value = item.id;
  try {
    await authRequest.delete(`/admin/media/${item.id}`);
    notifySuccess(t('admin.media.deleted'));

    const deletedRoot = items.value.some((root) => root.id === item.id);
    if (deletedRoot && items.value.length === 1 && page.value > 1) {
      // Last row on the page: step back instead of landing on an
      // empty page that still claims results exist.
      page.value--;
    } else {
      await fetchItems();
    }
  } catch (err: unknown) {
    if (isUnauthorizedOrForbidden(err)) return;
    notifyError(
      t('admin.media.deleteFailed') + getSafeApiErrorMessage(err, 'admin.media.unknownError')
    );
  } finally {
    deletingId.value = '';
  }
}

/* =========================
   Display helpers
   ========================= */

function typeLabel(type: string): string {
  switch (type) {
    case 'movie':
      return t('admin.media.movie');
    case 'show':
      return t('admin.media.show');
    case 'episode':
      return t('admin.media.episode');
    default:
      return type;
  }
}

function libraryName(id: string): string {
  return libraryNames.value.get(id) ?? id ?? '—';
}

function providerName(id: string): string {
  return providerNames.value.get(id) ?? id ?? '—';
}

function statusLabel(status: string): string {
  if (status === 'available') return t('admin.media.statusAvailable');
  if (status === 'missing') return t('admin.media.statusMissing');
  return status;
}

function formatEpisodeCode(ep: AdminItem): string {
  const season = ep.season ?? '–';
  const episode = ep.episode != null ? String(ep.episode).padStart(2, '0') : '–';
  return `${season}x${episode}`;
}

function formatDate(iso: string): string {
  // Preserve the '' fallback for empty input so the table layout does
  // not shift between rows with and without a date.
  return formatDateForLocale(iso, '');
}

/* =========================
   Lifecycle
   ========================= */

onMounted(() => {
  void loadTaxonomy();
  void fetchItems();
});

onBeforeUnmount(() => {
  if (searchDebounce) window.clearTimeout(searchDebounce);
  abortController?.abort();
});
</script>

<style scoped>
.admin-page {
  width: 100%;
}

.page-header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 16px;
  margin-bottom: 20px;
}

h1 {
  margin: 0;
  color: #e0e0e0;
  font-size: 24px;
  font-weight: 800;
}

.page-subtitle {
  margin: 6px 0 0;
  color: #666688;
  font-size: 13px;
  line-height: 1.45;
}

.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}

.toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  margin-bottom: 16px;
}

.search-wrap {
  position: relative;
  flex: 1 1 220px;
}

.search-input {
  width: 100%;
  box-sizing: border-box;
  padding: 8px 32px 8px 12px;
  background: #0a0a14;
  border: 1px solid #1a1a2e;
  border-radius: 4px;
  color: #ccccee;
  font-size: 13px;
  outline: none;
}

.search-input:focus {
  border-color: #6c63ff;
}

.clear-btn {
  position: absolute;
  top: 50%;
  right: 6px;
  transform: translateY(-50%);
  padding: 2px 8px;
  background: transparent;
  border: none;
  border-radius: 4px;
  color: #aaaacc;
  cursor: pointer;
  font-size: 16px;
  line-height: 1;
}

.clear-btn:hover:not(:disabled) {
  color: #ccccee;
}

.filter-select {
  padding: 8px 10px;
  background: #0a0a14;
  border: 1px solid #1a1a2e;
  border-radius: 4px;
  color: #aaaacc;
  font-size: 13px;
}

.filter-select:disabled,
.search-input:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.ghost-btn {
  padding: 8px 14px;
  color: #aaaacc;
  background: transparent;
  border: 1px solid #2a2a3e;
  border-radius: 8px;
  cursor: pointer;
  font-size: 13px;
  transition:
    border-color 0.15s ease,
    color 0.15s ease,
    opacity 0.15s ease;
}

.ghost-btn:hover:not(:disabled) {
  color: #ccccee;
  border-color: #3a3a5e;
}

.ghost-btn:disabled {
  cursor: not-allowed;
  opacity: 0.5;
}

.error-banner {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  margin-bottom: 16px;
  padding: 12px 14px;
  border: 1px solid rgba(255, 107, 107, 0.35);
  border-radius: 8px;
  background: rgba(255, 107, 107, 0.08);
  color: #ff6b6b;
  font-size: 13px;
}

.result-info {
  color: #555577;
  font-size: 12px;
  margin-bottom: 12px;
}

.table-wrap {
  overflow-x: auto;
}

.table-wrap[aria-busy='true'] {
  opacity: 0.55;
}

.media-table {
  width: 100%;
  min-width: 760px;
  border-collapse: separate;
  border-spacing: 0 2px;
  font-size: 13px;
}

.media-table th {
  padding: 4px 12px;
  color: #555577;
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 0.04em;
  text-align: left;
  text-transform: uppercase;
}

.media-row td {
  padding: 8px 12px;
  background: #12121e;
  color: #ccccee;
  vertical-align: middle;
}

.media-row td:first-child {
  border-radius: 4px 0 0 4px;
}

.media-row td:last-child {
  border-radius: 0 4px 4px 0;
}

.media-row:hover td {
  background: #1a1a32;
}

.ep-row td {
  background: #0e0e18;
  font-size: 12px;
}

.ep-row:hover td {
  background: #16162e;
}

.col-exp,
.exp-cell {
  width: 32px;
  padding-right: 0 !important;
}

.expand-btn {
  padding: 2px 6px;
  background: transparent;
  border: none;
  border-radius: 4px;
  color: #6c63ff;
  cursor: pointer;
  font-size: 10px;
}

.expand-btn:disabled {
  color: #3a3a55;
  cursor: default;
}

.item-type {
  display: inline-block;
  font-size: 11px;
  padding: 2px 6px;
  border-radius: 3px;
  min-width: 52px;
  text-align: center;
  font-weight: 600;
  text-transform: uppercase;
}

.item-type.movie {
  background: #1a2a3e;
  color: #4fc3f7;
}

.item-type.show {
  background: #2a1a3e;
  color: #ab47bc;
}

.item-type.episode {
  background: #1a3a2a;
  color: #66bb6a;
}

.title-cell {
  max-width: 340px;
}

.item-title {
  font-weight: 600;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.ep-title {
  font-size: 12px;
  font-weight: 400;
}

.ep-number {
  color: #6c63ff;
  font-weight: 600;
  font-size: 11px;
  margin-right: 8px;
  white-space: nowrap;
}

.ep-count {
  color: #555577;
  font-size: 11px;
  margin-left: 8px;
  white-space: nowrap;
}

.parent-title {
  display: block;
  color: #555577;
  font-size: 11px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.muted-cell {
  color: #555577;
  font-size: 12px;
  white-space: nowrap;
}

.status-badge {
  display: inline-block;
  font-size: 11px;
  padding: 2px 6px;
  border-radius: 3px;
  font-weight: 600;
}

.status-badge.available {
  background: #1a3a2a;
  color: #66bb6a;
}

.status-badge.missing {
  background: #3a2a1a;
  color: #ff9800;
}

.delete-btn {
  padding: 4px 10px;
  border: 1px solid #3a1a1a;
  border-radius: 4px;
  background: transparent;
  color: #ff6b6b;
  cursor: pointer;
  font-size: 11px;
}

.delete-btn:hover:not(:disabled) {
  background: #2a1a1a;
}

.delete-btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.expand-btn:focus-visible,
.delete-btn:focus-visible,
.ghost-btn:focus-visible,
.clear-btn:focus-visible,
.pagination button:focus-visible {
  outline: 2px solid #6c63ff;
  outline-offset: 1px;
}

.loading {
  color: #555577;
  font-size: 14px;
  padding: 20px 0;
}

.empty {
  color: #555577;
  text-align: center;
  padding: 40px 0;
}

.pagination {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-top: 16px;
  justify-content: center;
}

.pagination button {
  padding: 6px 14px;
  background: #12121e;
  border: 1px solid #1a1a2e;
  border-radius: 4px;
  color: #aaaacc;
  cursor: pointer;
  font-size: 12px;
}

.pagination button:disabled {
  opacity: 0.3;
  cursor: not-allowed;
}

.pagination button:hover:not(:disabled) {
  background: #1a1a32;
}

.page-info {
  color: #555577;
  font-size: 13px;
}
</style>

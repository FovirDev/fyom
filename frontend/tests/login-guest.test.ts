/**
 * Guest browsing entry on the login page.
 *
 * Locks three behaviours:
 *  1. The guest button renders only when the public system status
 *     reports guest_enabled.
 *  2. Clicking it probes the anonymous guest session and lands on
 *     the redirect target as the guest user.
 *  3. When the probe fails (guest disabled server-side), an error is
 *     shown and the user stays on /login.
 */
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { mount, flushPromises } from '@vue/test-utils';
import { createPinia, type Pinia } from 'pinia';
import { createRouter, createMemoryHistory, type Router } from 'vue-router';
import { defineComponent, h } from 'vue';

const mockGet = vi.fn();
const mockPost = vi.fn();

vi.mock('@/api/request', () => ({
  authRequest: {
    get: (...args: unknown[]) => mockGet(...args),
    post: (...args: unknown[]) => mockPost(...args),
    put: vi.fn(),
    delete: vi.fn(),
  },
  apiRequest: {
    get: (...args: unknown[]) => mockGet(...args),
    post: (...args: unknown[]) => mockPost(...args),
    put: vi.fn(),
    delete: vi.fn(),
  },
}));

import i18n from '@/plugins/i18n';
import LoginView from '@/views/LoginView.vue';
import { useUserStore } from '@/stores/user';

function envelope(payload: unknown) {
  return { data: { code: 0, message: 'ok', data: payload }, status: 200, statusText: 'OK' };
}

let guestEnabledFlag = false;
let guestMeOK = false;

const HomeStub = defineComponent({
  name: 'HomeStub',
  setup() {
    return () => h('div', 'home');
  },
});

async function mountLogin() {
  const pinia: Pinia = createPinia();
  const router: Router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/login', component: LoginView },
      { path: '/', component: HomeStub },
    ],
  });
  router.push('/login');
  await router.isReady();
  const wrapper = mount(LoginView, {
    global: { plugins: [pinia, i18n, router] },
  });
  await flushPromises();
  return { wrapper, pinia, router };
}

interface ButtonHost {
  findAll: (selector: string) => { text: () => string; trigger: (event: string) => Promise<void> }[];
}

function guestButton(wrapper: ButtonHost) {
  return wrapper.findAll('button').find((b) => b.text().includes('Continue as guest'));
}

beforeEach(() => {
  mockGet.mockReset();
  mockPost.mockReset();
  guestEnabledFlag = false;
  guestMeOK = false;
  mockGet.mockImplementation((url) => {
    if (url === '/system/status') {
      return Promise.resolve(
        envelope({
          initialized: true,
          allow_registration: false,
          guest_enabled: guestEnabledFlag,
          default_locale: 'en',
          supported_locales: ['en', 'zh', 'ja'],
        }),
      );
    }
    if (url === '/auth/oidc/config') {
      return Promise.resolve(envelope({ enabled: false }));
    }
    if (url === '/auth/me') {
      if (guestMeOK) {
        return Promise.resolve(envelope({ user_id: 'guest-id', username: 'guest', role: 'guest' }));
      }
      return Promise.reject({
        response: { status: 401, data: { code: 401, message: 'guest disabled', error_code: 'guest_disabled' } },
      });
    }
    return Promise.reject(new Error('unexpected url ' + url));
  });
});

describe('LoginView guest entry', () => {
  it('renders the guest button only when guest_enabled is true', async () => {
    guestEnabledFlag = true;
    const enabled = await mountLogin();
    expect(guestButton(enabled.wrapper)).toBeTruthy();

    guestEnabledFlag = false;
    const disabled = await mountLogin();
    expect(guestButton(disabled.wrapper)).toBeUndefined();
  });

  it('clicking guest probes the session and navigates home as guest', async () => {
    guestEnabledFlag = true;
    guestMeOK = true;
    const { wrapper, pinia, router } = await mountLogin();
    const btn = guestButton(wrapper);
    expect(btn).toBeTruthy();
    if (!btn) throw new Error('guest button missing');
    await btn.trigger('click');
    await flushPromises();
    expect(router.currentRoute.value.path).toBe('/');
    expect(useUserStore(pinia).isGuest).toBe(true);
  });

  it('shows an error and stays on /login when the probe fails', async () => {
    guestEnabledFlag = true;
    guestMeOK = false;
    const { wrapper, router } = await mountLogin();
    const btn = guestButton(wrapper);
    if (!btn) throw new Error('guest button missing');
    await btn.trigger('click');
    await flushPromises();
    expect(router.currentRoute.value.path).toBe('/login');
    expect(wrapper.text()).toContain('Guest browsing is not available right now.');
  });
});

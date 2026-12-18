import * as path from 'node:path';
import { defineConfig } from '@rspress/core';
import rehypeRepoLinks, { isRepoRelativeUrl } from './plugins/rehype-repo-links.mjs';

const REPO = 'https://github.com/fyom-org/fyom';
// Served by GitHub Pages from the repository root, under its custom domain.
const BASE = '/';
const ORIGIN = 'https://fyom.yon.im';

const TAGLINE = {
  en: 'A lightweight, self-hosted media catalog — no transcoding, no scraping, no fuss.',
  zh: '轻量的自托管媒体库 —— 不转码、不刮削、不折腾。',
  ja: '軽量なセルフホスト型メディアカタログ。トランスコードなし、スクレイピングなし。',
};

export default defineConfig({
  root: path.join(__dirname, 'docs'),
  base: BASE,
  siteOrigin: ORIGIN,
  // The nav already points at the right language; do not bounce visitors away from a URL they opened.
  route: {
    localeRedirect: 'never',
  },
  title: 'fyom',
  description: TAGLINE.en,
  lang: 'en',
  // The app icon (build/appicon.png, scaled): the browser tab, the
  // home screen and the nav logo all show it.
  icon: '/icon-192.png',
  logo: '/icon-192.png',
  head: [
    ['link', { rel: 'icon', type: 'image/png', sizes: '32x32', href: '/favicon-32.png' }],
    ['link', { rel: 'icon', type: 'image/png', sizes: '192x192', href: '/icon-192.png' }],
    ['link', { rel: 'icon', type: 'image/png', sizes: '512x512', href: '/icon-512.png' }],
    ['link', { rel: 'apple-touch-icon', sizes: '180x180', href: '/apple-touch-icon.png' }],
    ['link', { rel: 'manifest', href: '/site.webmanifest' }],
  ],
  locales: [
    { lang: 'en', label: 'English', title: 'fyom', description: TAGLINE.en },
    { lang: 'zh', label: '简体中文', title: 'fyom', description: TAGLINE.zh },
    { lang: 'ja', label: '日本語', title: 'fyom', description: TAGLINE.ja },
  ],
  themeConfig: {
    socialLinks: [{ icon: 'github', mode: 'link', content: REPO }],
    lastUpdated: true,
    // llms.txt is still generated; only the on-page hint is hidden.
    llmsUI: { injectLlmsHint: false },
  },
  markdown: {
    // Links that stay relative point at the repository; rehypeRepoLinks resolves them.
    link: {
      checkDeadLinks: { excludes: isRepoRelativeUrl },
    },
    rehypePlugins: [[rehypeRepoLinks, { base: BASE }]],
  },
});

/**
 * Makes the relative links in the repository's Markdown work on the site.
 *
 * The site pulls a handful of files from the repository through symlinks
 * (README, CHANGELOG and docs/*). Those files link to each other, and to
 * source files, with paths relative to their real location. Rspress
 * resolves them correctly, but its route table is built from the symlink
 * paths, so it reports the site links as dead and leaves every unresolved
 * URL untouched. This plugin runs after Rspress's link plugin and points
 * each remaining relative URL somewhere that exists:
 *
 * - a document the site publishes  -> its route on the site
 * - anything else in the repo     -> the file on GitHub, `main` branch
 *
 * Relative URLs that Rspress already resolved are absolute by now, so
 * they are left alone.
 */
import fs from 'node:fs';
import path from 'node:path';
import { visit } from 'unist-util-visit';

const REPO_URL = 'https://github.com/fyom-org/fyom';
const BRANCH = 'main';
// The site lives in `<repo>/docs-site`; the documents it publishes live in the repo.
const REPO_ROOT = path.resolve(process.cwd(), '..');

// Real path of a published document (relative to the repo) -> route on the site.
const PAGES = new Map([
  ['README.md', '/intro'],
  ['CHANGELOG.md', '/changelog'],
  ['docs/ARCHITECTURE.md', '/docs/ARCHITECTURE'],
  ['docs/ROADMAP.md', '/docs/ROADMAP'],
  ['docs/desktop-config.md', '/docs/desktop-config'],
  ['docs/i18n.md', '/docs/i18n'],
  ['docs/security-library-access.md', '/docs/security-library-access'],
  ['docs/static_asset_serving.md', '/docs/static_asset_serving'],
  ['docs/external-player-fallback.md', '/docs/external-player-fallback'],
  ['docs/playwright_test.md', '/docs/playwright_test'],
  ['docs/e2e-debug-guide.md', '/docs/e2e-debug-guide'],
]);

/** A URL Rspress left unresolved: not absolute, not a site route, not a fragment. */
export const isRepoRelativeUrl = (url) =>
  typeof url === 'string' && url !== '' && !/^(?:[a-z][a-z0-9+.-]*:|\/|#)/i.test(url);

const splitSuffix = (url) => {
  const [, target, suffix = ''] = url.match(/^([^?#]*)([?#].*)?$/);
  return [target, suffix];
};

export default function rehypeRepoLinks() {
  return (tree, file) => {
    const realDir = path.dirname(fs.realpathSync(file.path));

    // In the HTML tree, links are `a[href]` and images are `img[src]`.
    const isLink = (node) => node.type === 'element' && (node.tagName === 'a' || node.tagName === 'img');
    visit(tree, isLink, (node) => {
      const attr = node.properties?.href ?? node.properties?.src;
      if (!isRepoRelativeUrl(attr)) return;

      const [target, suffix] = splitSuffix(decodeURI(attr));
      const realTarget = path.resolve(realDir, target);
      const rel = path.relative(REPO_ROOT, realTarget);
      const kind = fs.existsSync(realTarget) && fs.statSync(realTarget).isDirectory() ? 'tree' : 'blob';
      const onGitHub = `${REPO_URL}/${kind}/${BRANCH}/${rel
        .split(path.sep)
        .map(encodeURIComponent)
        .join('/')}`;

      const route = PAGES.get(rel);
      node.properties = { ...node.properties, [node.tagName === 'img' ? 'src' : 'href']: (route ?? onGitHub) + suffix };
    });
  };
}

import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';

import { ActionController } from '../web/booba/actions.js';
import { encodeKey } from '../web/booba/key_encoder.js';
import { progressText, withProgress } from '../web/download.js';

const root = path.resolve(import.meta.dirname, '..', 'web');
const demos = ['snake'];

const requiredFiles = [
  'index.html',
  'site.css',
  'site.js',
  'download.js',
  'wasm_exec.js',
  'LICENSE',
  'booba/booba.js',
  'ntwebterm/ntwebterm.js',
  'ntwebterm/ghostty-vt.wasm',
  ...demos.flatMap((d) => [`demos/${d}.wasm`, `demos/${d}.size`]),
];

for (const rel of requiredFiles) {
  const full = path.join(root, rel);
  const st = await fs.stat(full);
  assert.ok(st.isFile() && st.size > 0, `expected non-empty file: web/${rel}`);
}

for (const d of demos) {
  const bytes = await fs.readFile(path.join(root, 'demos', `${d}.wasm`));
  assert.deepEqual([...bytes.subarray(0, 4)], [0x00, 0x61, 0x73, 0x6d], `${d}.wasm missing WASM magic`);
  assert.equal(WebAssembly.validate(bytes), true, `${d}.wasm failed WebAssembly.validate`);
  const size = Number(await fs.readFile(path.join(root, 'demos', `${d}.size`), 'utf8'));
  assert.equal(size, bytes.length, `${d}.size is not the size of ${d}.wasm`);
}

const html = await fs.readFile(path.join(root, 'index.html'), 'utf8');
assert.match(await fs.readFile(path.join(root, 'site.js'), 'utf8'), /demos\/snake\.wasm/, 'site.js does not load the demo');

const hrefRe = /\b(?:href|src)="([^"]+)"/g;
for (const match of html.matchAll(hrefRe)) {
  const ref = match[1];
  if (ref.startsWith('http://') || ref.startsWith('https://') || ref.startsWith('?') || ref.startsWith('#')) {
    continue;
  }
  if (ref.endsWith('/')) {
    // A directory link (the guide at docs/, which only `task web:site` builds): when the directory
    // is there it must have an index page.
    const dir = await fs.stat(path.join(root, ref)).catch(() => null);
    if (dir) {
      const index = await fs.stat(path.join(root, ref, 'index.html'));
      assert.ok(index.isFile() && index.size > 0, `directory link in index.html has no index page: ${ref}`);
    }
    continue;
  }
  const st = await fs.stat(path.join(root, ref));
  assert.ok(st.isFile(), `broken relative reference in index.html: ${ref}`);
}

// Guard BoobaTerminal call sites in site.js against booba.js's actual class surface.
const siteJS = await fs.readFile(path.join(root, 'site.js'), 'utf8');
const boobaJS = await fs.readFile(path.join(root, 'booba', 'booba.js'), 'utf8');
const siteCodeNoStrings = siteJS.replace(/'[^']*'|`[^`]*`/g, '""');
for (const match of siteCodeNoStrings.matchAll(/\bbooba\.([A-Za-z_][A-Za-z0-9_]*)\b/g)) {
  const prop = match[1];
  const definedInClass =
    new RegExp(`\\b(?:async\\s+|get\\s+|set\\s+)?${prop}\\s*\\(`).test(boobaJS) ||
    new RegExp(`\\bthis\\.${prop}\\s*=`).test(boobaJS);
  assert.equal(definedInClass, true, `site.js references nonexistent BoobaTerminal member: booba.${prop}`);
}
assert.match(siteJS, /canEncode\s*:/, 'site.js must pass an { canEncode, encode } ActionKeyEncoder object');

// Verify ActionController activates actions cleanly with the encoder shape used in site.js.
let sent = null;
const encoder = {
  canEncode: (gesture) => encodeKey(gesture, {}) !== null,
  encode: (gesture) => encodeKey(gesture, {}),
};
const ctrl = new ActionController({
  canSendKey: (g) => encoder.canEncode(g),
  sendKey: (g) => {
    sent = encoder.encode(g);
    return sent !== null;
  },
});
ctrl.setConnected(true);
ctrl.setReadOnly(false);
ctrl.publish({
  version: 1,
  instance: 'check',
  context: 'ntconsole-snake',
  revision: 1,
  actions: [{ id: 'pause', label: 'Pause', enabled: true, keys: [{ key: 'space', modifiers: [] }], preferred: 0 }],
  short: ['pause'],
  full: [['pause']],
});
assert.equal(ctrl.canActivate('pause', 0), true, 'expected ActionController action to be activatable');
assert.equal(ctrl.capture('pause', 0)(), true, 'expected ActionController capture()() to succeed');
assert.equal(sent, ' ', 'expected space gesture to encode to " "');

// The download reports what has arrived and passes it on unchanged.
const parts = [new Uint8Array([1, 2, 3]), new Uint8Array([4, 5])];
const body = new ReadableStream({
  start(c) {
    parts.forEach((part) => c.enqueue(part));
    c.close();
  },
});
const reports = [];
const counted = withProgress(new Response(body, { headers: { 'Content-Type': 'application/wasm' } }), (n) => reports.push(n));
assert.equal(counted.headers.get('Content-Type'), 'application/wasm', 'instantiateStreaming needs the content type');
assert.deepEqual([...new Uint8Array(await counted.arrayBuffer())], [1, 2, 3, 4, 5]);
assert.deepEqual(reports, [3, 5]);
assert.throws(() => withProgress(new Response('', { status: 404 }), () => {}), /HTTP 404/);
assert.equal(progressText(3_400_000, 10_000_000), '34%');
assert.equal(progressText(11, 10), '100%', 'a size from an older build must not pass 100%');
assert.equal(progressText(3_400_000, NaN), '3.4 MB', 'without a size, what has arrived');

console.log(`check-site ok: verified ${requiredFiles.length} assets, ${demos.length} WASM demos, and BoobaTerminal bindings`);

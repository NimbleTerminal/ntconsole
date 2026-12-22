import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';

import { ActionController } from '../web/booba/actions.js';
import { encodeKey } from '../web/booba/key_encoder.js';

const root = path.resolve(import.meta.dirname, '..', 'web');
const demos = ['snake'];

const requiredFiles = [
  'index.html',
  'site.css',
  'site.js',
  'wasm_exec.js',
  'LICENSE',
  'booba/booba.js',
  'ntwebterm/ntwebterm.js',
  'ntwebterm/ghostty-vt.wasm',
  ...demos.map((d) => `demos/${d}.wasm`),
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

console.log(`check-site ok: verified ${requiredFiles.length} assets, ${demos.length} WASM demos, and BoobaTerminal bindings`);

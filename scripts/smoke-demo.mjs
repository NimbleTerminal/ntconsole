import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';

import { decodeActionStatus } from '../web/booba/action_status.js';
import { encodeKey } from '../web/booba/key_encoder.js';
import { TerminalSequenceObserver } from '../web/booba/terminal_sequences.js';

const webDir = path.resolve(import.meta.dirname, '..', 'web');
const wasmExecCode = await fs.readFile(path.join(webDir, 'wasm_exec.js'), 'utf8');

function parseOSC7501Report(payload) {
  const report = { id: '', state: '', app: '', kind: '', message: '' };
  for (const field of payload.split(':')) {
    const eq = field.indexOf('=');
    if (eq < 0) continue;
    const key = field.slice(0, eq);
    const val = field.slice(eq + 1);
    if (key === 'id') report.id = val;
    else if (key === 'state') report.state = val;
    else if (key === 'app') report.app = val;
    else if (key === 'kind') report.kind = val;
    else if (key === 'msg') report.message = Buffer.from(val, 'base64').toString('utf8');
  }
  return report;
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function smokeDemo(name, steps) {
  const wasmBytes = await fs.readFile(path.join(webDir, 'demos', `${name}.wasm`));

  const timers = new Set();
  const makeTimer = (fn, wrap) => (...args) => {
    const handle = fn(...args);
    timers.add(handle);
    return wrap ? wrap(handle) : handle;
  };

  let exitCode = null;
  const ctx = vm.createContext({
    Object,
    Array,
    Function,
    String,
    Number,
    Boolean,
    Symbol,
    Math,
    Date,
    RegExp,
    Error,
    TypeError,
    RangeError,
    SyntaxError,
    URIError,
    EvalError,
    ReferenceError,
    Map,
    Set,
    WeakMap,
    WeakSet,
    Promise,
    Proxy,
    Reflect,
    JSON,
    Intl,
    ArrayBuffer,
    SharedArrayBuffer,
    DataView,
    Int8Array,
    Uint8Array,
    Uint8ClampedArray,
    Int16Array,
    Uint16Array,
    Int32Array,
    Uint32Array,
    Float32Array,
    Float64Array,
    BigInt,
    BigInt64Array,
    BigUint64Array,
    TextEncoder,
    TextDecoder,
    WebAssembly,
    performance,
    crypto: globalThis.crypto ?? crypto.webcrypto,
    console,
    setTimeout: makeTimer(setTimeout),
    clearTimeout: (h) => {
      timers.delete(h);
      clearTimeout(h);
    },
    setInterval: makeTimer(setInterval),
    clearInterval: (h) => {
      timers.delete(h);
      clearInterval(h);
    },
    queueMicrotask,
  });
  ctx.globalThis = ctx;
  ctx.window = ctx;
  ctx.self = ctx;

  vm.runInContext(wasmExecCode, ctx, { filename: 'wasm_exec.js' });
  const go = vm.runInContext('new Go()', ctx);
  go.exit = (code) => {
    exitCode = code;
  };

  let latestStatus = null;
  let totalOutputBytes = 0;

  const observer = new TerminalSequenceObserver({
    lifecycle: () => {},
    osc: (body) => {
      if (body === '7501;?') {
        ctx.bubbletea_write('\x1b]7501;?:state,msg,app\x1b\\');
        return;
      }
      // Respond to standard CSI/OSC queries gracefully; decode OSC 7501 reports.
      if (body.startsWith('7501;')) {
        const report = parseOSC7501Report(body.slice('7501;'.length));
        if (report.state && report.state !== 'clear') {
          const decoded = decodeActionStatus(report);
          if (decoded) {
            latestStatus = decoded;
          }
        }
      }
    },
  });

  const drain = () => {
    if (ctx.bubbletea_exited === true) {
      if (typeof ctx.bubbletea_final === 'string' && ctx.bubbletea_final.length > 0) {
        totalOutputBytes += ctx.bubbletea_final.length;
        observer.scan(ctx.bubbletea_final);
        ctx.bubbletea_final = '';
      }
      return;
    }
    if (typeof ctx.bubbletea_read === 'function') {
      const chunk = ctx.bubbletea_read();
      if (chunk) {
        totalOutputBytes += chunk.length;
        observer.scan(chunk);
        if (chunk.includes('\x1b[c')) {
          ctx.bubbletea_write('\x1b[?62;4c');
        }
      }
    }
  };

  const waitFor = async (predicate, desc, timeoutMs = 4000) => {
    const deadline = Date.now() + timeoutMs;
    while (Date.now() < deadline) {
      drain();
      if (predicate()) return;
      await sleep(15);
    }
    throw new Error(`${name}: timed out waiting for ${desc} (last summary=${latestStatus?.summary ?? 'none'})`);
  };

  try {
    const { instance } = await WebAssembly.instantiate(wasmBytes, go.importObject);
    const runPromise = go.run(instance);

    await waitFor(() => typeof ctx.bubbletea_read === 'function' && typeof ctx.bubbletea_resize === 'function', 'WASM bridge registration');
    ctx.bubbletea_resize(110, 32);

    await waitFor(() => latestStatus !== null, 'initial OSC 7501 action snapshot');
    assert.ok(totalOutputBytes > 100, `${name}: expected terminal output`);

    for (const step of steps) {
      const prevSummary = latestStatus?.summary ?? '';
      ctx.bubbletea_write(step.input);
      if (step.expectChanged) {
        await waitFor(() => latestStatus && latestStatus.summary !== prevSummary, 'summary change after input');
      } else {
        await waitFor(() => latestStatus?.summary.includes(step.expect), `summary containing "${step.expect}"`);
      }
    }

    const quit = latestStatus.snapshot.actions.find((a) => a.label === 'Quit');
    assert.ok(quit, `${name}: missing Quit action in snapshot`);
    const gesture = quit.keys[quit.preferred ?? 0];
    const encodedQuit = encodeKey(gesture, {});
    assert.ok(encodedQuit, `${name}: failed to encode Quit gesture`);

    ctx.bubbletea_write(encodedQuit);
    await waitFor(() => ctx.bubbletea_exited === true, 'bubbletea_exited');
    await Promise.race([runPromise, sleep(2000)]);
    assert.equal(ctx.bubbletea_exited, true, `${name}: expected bubbletea_exited === true`);
    assert.equal(exitCode ?? 0, 0, `${name}: expected zero exit code, got ${exitCode}`);

    console.log(`smoke-demo ok: ${name} (${latestStatus.snapshot.actions.length} actions, ${totalOutputBytes} bytes rendered)`);
  } finally {
    for (const h of timers) {
      clearTimeout(h);
      clearInterval(h);
    }
  }
}

await smokeDemo('snake', [
  { input: '\x1b[Z', expect: 'keys=game' }, // shift+tab
  { input: '\x1b[A', expect: 'autopilot=off' }, // the up arrow takes over
  { input: '\x1b[<0;5;5M\x1b[<0;5;5m', expect: 'keys=console' }, // a click on the console
  { input: '/level tw\t\r', expect: 'level=Two Rooms' }, // tab completes and quotes the name
  { input: '/speed 20\r', expect: 'speed=20' },
  { input: '/pause\r', expect: 'paused=on' },
  { input: '/resume 1\r', expect: 'paused=off' }, // from a goroutine, a second later
  { input: "don't panic\r", expect: "don't panic" },
  { input: '\x1b[Z', expect: 'keys=game' }, // so that the q that follows quits
]);

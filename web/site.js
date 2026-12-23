import {
  BoobaTerminal,
  installActionBar,
  installRendererHud,
  parseRendererFromURL,
} from './booba/booba.js';
import { progressText, withProgress } from './download.js';

const WASM = 'demos/snake.wasm';
// Its size, which the build records: a server that compresses it gives only the compressed length.
const SIZE = 'demos/snake.size';

document.getElementById('restart').addEventListener('click', () => window.location.reload());

const status = document.getElementById('status');
const setStatus = (text) => {
  status.textContent = text;
};

// download fetches the game, showing its progress in the terminal, which is blank until it starts.
async function download(terminal) {
  let shown;
  const show = (text) => {
    if (text === shown) return;
    shown = text;
    setStatus(text);
    terminal?.write(`\r\x1b[2K${text}`);
  };
  show('Downloading the game…');
  const [response, total] = await Promise.all([
    fetch(WASM),
    fetch(SIZE).then((r) => (r.ok ? r.text() : NaN)).then(Number).catch(() => NaN),
  ]);
  return withProgress(response, (received) => show(`Downloading the game… ${progressText(received, total)}`));
}

async function start() {
  if (typeof Go !== 'function') {
    throw new Error('wasm_exec.js did not load');
  }

  const controls = document.getElementById('controls');
  const booba = new BoobaTerminal('terminal', {
    fontSize: 15,
    renderer: parseRendererFromURL() ?? 'auto',
    allowOSC7501Actions: true,
    theme: {
      background: '#08101c',
      foreground: '#e4e8ee',
    },
  });
  booba.onStatusChange = (_state, text) => setStatus(text);
  booba.onActionError = (err) => console.warn('booba action error:', err);

  setStatus('Initializing terminal…');
  await booba.init();
  booba.setActionKeyEncoder({
    canEncode: (gesture) => booba.encodeKey(gesture) !== null,
    encode: (gesture) => booba.encodeKey(gesture),
  });
  installActionBar(booba.actions, {
    parent: controls,
    openKeyboard: () => booba.focus(),
    onLayout: () => booba.fitAddon?.fit(),
  });
  // A click on a button leaves the keyboard with the terminal.
  controls.addEventListener('mousedown', (event) => event.preventDefault());
  if (booba.terminal) {
    installRendererHud(booba.terminal, {
      parent: document.getElementById('renderer'), // the game fills the terminal, so not over it
      className: 'renderer-hud',
      bindToggleHotkey: false, // every key is the console's
    });
  }

  const go = new Go();
  let result;
  try {
    result = await WebAssembly.instantiateStreaming(download(booba.terminal), go.importObject);
  } catch (err) {
    booba.terminal?.write(`\r\n${err.message}\r\nRestart tries again.`);
    throw err;
  }

  setStatus('Starting Go runtime…');
  booba.terminal?.write('\r\x1b[2K');
  go.run(result.instance).catch((err) => {
    console.error('Go WASM exited with error:', err);
    setStatus(`Exited: ${err.message}`);
  });

  booba.connectWasm();
  booba.focus();
}

start().catch((err) => {
  console.error(err);
  setStatus(`Error: ${err.message}`);
  const container = document.getElementById('terminal');
  if (!container.hasChildNodes()) container.textContent = `Error: ${err.message}`; // no terminal to write to
});

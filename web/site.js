import {
  BoobaTerminal,
  installActionBar,
  installRendererHud,
  parseRendererFromURL,
} from './booba/booba.js';

const WASM = 'demos/snake.wasm';

document.getElementById('restart').addEventListener('click', () => window.location.reload());

const status = document.getElementById('status');
const setStatus = (text) => {
  status.textContent = text;
};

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

  setStatus(`Fetching ${WASM}…`);
  const go = new Go();
  const result = await WebAssembly.instantiateStreaming(fetch(WASM), go.importObject);

  setStatus('Starting Go runtime…');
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
});

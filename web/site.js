// The page reads a profile, one the person chooses from their disk or the
// page's own sample, and hands it to the viewer, the same program that runs
// in a terminal, built for the browser. Two are handed over to be compared.
// Nothing is sent anywhere.
const status = document.querySelector('#status');
const loading = document.querySelector('#loading');
const empty = document.querySelector('#empty');
const title = document.querySelector('#title');
const asked = new URLSearchParams(location.search);

function failed(error) {
  loading.hidden = true;
  empty.hidden = true;
  status.dataset.error = '';
  status.textContent = `Could not show the profile: ${error.message}`;
  console.error(error);
}
// The viewer calls this when it cannot run: a file that is not a profile it
// reads, say.
globalThis.flamingoFailed = message => failed(new Error(message));

function stored(key) {
  try { return localStorage.getItem(key) || ''; } catch { return ''; }
}
function store(key, value) {
  try { localStorage.setItem(key, value); } catch { /* a page with no storage forgets */ }
}

// The panel of keys opens and closes from the bar, and stays as it was left.
// A link may ask for it open: ?keys.
const keys = document.querySelector('#keys');
const panel = document.querySelector('#panel');
function showPanel(open) {
  panel.hidden = !open;
  keys.setAttribute('aria-expanded', String(open));
}
keys.addEventListener('click', () => {
  showPanel(panel.hidden);
  store('flamingo.panel', panel.hidden ? 'closed' : 'open');
});
showPanel(asked.has('keys') || stored('flamingo.panel') === 'open');

// The viewer shows what it is given for as long as it runs, so anything
// else, another profile, the two the other way round, another module, is
// shown by loading the page again. What is to be shown then is kept in this
// browser for the moment that takes, and nowhere else.
const handoff = {
  store(mode) {
    return new Promise((resolve, reject) => {
      const request = indexedDB.open('flamingo', 1);
      request.onupgradeneeded = () => request.result.createObjectStore('handoff');
      request.onerror = () => reject(request.error);
      request.onsuccess = () => resolve(request.result.transaction('handoff', mode).objectStore('handoff'));
    });
  },
  async put(files) {
    const store = await this.store('readwrite');
    return new Promise((resolve, reject) => {
      const request = store.put(files.map(file => ({ name: file.name, blob: file.blob || file })), 'next');
      request.onsuccess = resolve;
      request.onerror = () => reject(request.error);
    });
  },
  async take() {
    const store = await this.store('readwrite');
    return new Promise((resolve, reject) => {
      const request = store.get('next');
      request.onerror = () => reject(request.error);
      request.onsuccess = () => { store.delete('next'); resolve(request.result); };
    });
  },
};
// opened is the profiles the viewer has, each { name, bytes }: one, or two
// that are compared, before and then after.
let opened = null;
function reopen(files) {
  handoff.put(files).then(() => { location.href = './?open'; }, failed);
}
const again = () => opened.map(p => ({ name: p.name, blob: new Blob([p.bytes]) }));

// The module that is the person's own: everything outside it is dimmed.
const moduleInput = document.querySelector('#module');
moduleInput.value = stored('flamingo.module');
document.querySelector('#module-form').addEventListener('submit', event => {
  event.preventDefault();
  store('flamingo.module', moduleInput.value.trim());
  if (opened) reopen(again());
});

// download fetches the viewer and moves the loading bar as it arrives. The
// bar is a share of the binary's length, which only the build can say
// (demos/sizes.json): a server that compresses the file reports the
// compressed length, and the bytes counted here are the binary's own.
function download(name) {
  const bar = loading.querySelector('progress');
  const percent = document.querySelector('#loading-percent');
  let total = 0;
  let received = 0;
  fetch('demos/sizes.json').then(r => (r.ok ? r.json() : {})).then(sizes => { total = sizes[name] || 0; }, () => {});
  return fetch(`demos/${name}`).then(response => {
    if (!response.ok) throw new Error(`the viewer did not download (${response.status})`);
    const counted = response.body.pipeThrough(new TransformStream({
      transform(chunk, controller) {
        received += chunk.byteLength;
        if (total > 0) {
          bar.value = Math.min(received / total, 1);
          percent.textContent = `${Math.floor(100 * bar.value)}%`;
        }
        controller.enqueue(chunk);
      },
    }));
    return new Response(counted, { headers: { 'Content-Type': 'application/wasm' } });
  });
}

const bytesOf = file => (file.blob || file).arrayBuffer().then(buffer => ({ name: file.name, bytes: new Uint8Array(buffer) }));

// chosen resolves with what to show: one profile, or two to compare. It is
// the sample, when the address asks for it; what was chosen while something
// else was open; or the first files the person picks or drops.
function chosen() {
  let first;
  const picked = new Promise(resolve => { first = resolve; });
  let taken = asked.has('open') || asked.has('sample');
  // One file is a profile to open, and two are a pair to compare: in the
  // order they come, which from a file chooser is by name.
  const take = (files, pair) => {
    files = [...files];
    if (files.length === 0) return;
    if (files.length > 2 || (pair && files.length !== 2)) {
      status.dataset.error = '';
      status.textContent = pair || files.length > 2 ? 'Choose two profiles to compare: before, and after.' : '';
      return;
    }
    if (taken) {
      reopen(files);
      return;
    }
    taken = true;
    Promise.all(files.map(bytesOf)).then(first, failed);
  };
  const input = document.querySelector('#file');
  const pair = document.querySelector('#pair');
  input.addEventListener('change', () => take(input.files, false));
  pair.addEventListener('change', () => take(pair.files, true));
  for (const [label, target] of [['#choose', input], ['#compare', pair]]) {
    document.querySelector(label).addEventListener('keydown', event => {
      if (event.key === 'Enter' || event.key === ' ') target.click();
    });
  }
  addEventListener('dragover', event => { event.preventDefault(); document.body.classList.add('dropping'); });
  addEventListener('dragleave', () => document.body.classList.remove('dropping'));
  addEventListener('drop', event => {
    event.preventDefault();
    document.body.classList.remove('dropping');
    take(event.dataTransfer.files, false);
  });

  if (asked.has('open')) {
    history.replaceState(null, '', './');
    return handoff.take().then(next => {
      if (!next || next.length === 0) throw new Error('what was chosen is no longer here: choose it again');
      return Promise.all(next.map(bytesOf));
    });
  }
  if (asked.has('sample')) {
    document.querySelector('#sample').setAttribute('aria-current', 'page');
    return fetch('demos/sample.json').then(response => {
      if (!response.ok) throw new Error(`the sample did not download (${response.status})`);
      return response.arrayBuffer();
    }).then(buffer => [{ name: 'sample.json', bytes: new Uint8Array(buffer) }]);
  }
  return picked;
}

async function main() {
  if (!navigator.gpu) {
    status.dataset.error = '';
    status.textContent = 'This browser has no WebGPU, so the picture cannot be drawn. The terminal still starts and says so.';
  }
  const go = new Go();
  // The viewer is most of what the page downloads, so it starts at once,
  // and is compiled as it arrives, while the person chooses a profile.
  const [{ instance }, { BoobaTerminal, parseRendererFromURL }, profiles] = await Promise.all([
    WebAssembly.instantiateStreaming(download('flamingo.wasm'), go.importObject),
    import('./booba/booba.js'),
    chosen(),
  ]);
  opened = profiles;
  const names = profiles.map(p => p.name);
  title.textContent = names.join(' → ');
  document.title = `${names.join(' → ')} · flamingo`;
  empty.hidden = true;
  loading.querySelector('label').textContent = profiles.length === 2 ? 'Reading the two profiles' : 'Reading the profile';
  loading.querySelector('progress').removeAttribute('value');
  document.querySelector('#loading-percent').textContent = '';
  // The viewer takes its own copy of each from here when it starts.
  globalThis.flamingoProfiles = profiles.map(p => ({ name: p.name, bytes: p.bytes }));
  const module = stored('flamingo.module');
  go.argv = ['flamingo', ...(module ? ['--module', module] : []), ...names];
  let ended = false;
  go.run(instance).then(() => {
    ended = true;
    document.querySelector('#drive').hidden = true;
    if (!('error' in status.dataset)) status.textContent = 'The viewer has ended. Open a profile to run it again.';
  }, failed);
  const terminal = new BoobaTerminal('terminal', { renderer: parseRendererFromURL() });
  await terminal.init();
  addEventListener('pagehide', () => terminal.dispose(), { once: true });
  terminal.connectWasm();
  terminal.focus();
  loading.hidden = true;

  // The buttons press the viewer's keys, and give it the keyboard back.
  const drive = document.querySelector('#drive');
  drive.hidden = ended;
  drive.addEventListener('click', event => {
    const button = event.target.closest('button[data-keys]');
    if (!button || ended || typeof globalThis.bubbletea_write !== 'function') return;
    globalThis.bubbletea_write(button.dataset.keys);
    terminal.focus();
  });
  // Two that are compared can be compared the other way round.
  const swap = document.querySelector('#swap');
  swap.hidden = profiles.length !== 2;
  swap.addEventListener('click', () => reopen(again().reverse()));

  if (navigator.gpu && !ended && !('error' in status.dataset)) {
    status.textContent = profiles.length === 2
      ? 'Comparing the two in this tab. They were read here and sent nowhere.'
      : 'Running in this tab. The profile was read here and sent nowhere.';
  }
}
main().catch(failed);

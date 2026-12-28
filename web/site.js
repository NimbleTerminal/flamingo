// The page reads a profile, one the person chooses from their disk or the
// page's own sample, and hands it to the viewer, the same program that runs
// in a terminal, built for the browser. Nothing is sent anywhere.
const status = document.querySelector('#status');
const loading = document.querySelector('#loading');
const title = document.querySelector('#title');

function failed(error) {
  loading.hidden = true;
  status.dataset.error = '';
  status.textContent = `Could not show the profile: ${error.message}`;
  console.error(error);
}
// The viewer calls this when it cannot run: a file that is not a profile it
// reads, say.
globalThis.flamingoFailed = message => failed(new Error(message));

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

// chosen resolves with the profile to show: the sample, when the address
// asks for it, or the first file the person picks or drops.
function chosen() {
  if (new URLSearchParams(location.search).has('sample')) {
    document.querySelector('#sample').setAttribute('aria-current', 'page');
    return fetch('demos/sample.json').then(response => {
      if (!response.ok) throw new Error(`the sample did not download (${response.status})`);
      return response.arrayBuffer();
    }).then(buffer => ({ name: 'sample.json', bytes: new Uint8Array(buffer) }));
  }
  return new Promise(resolve => {
    const take = file => {
      if (file) file.arrayBuffer().then(buffer => resolve({ name: file.name, bytes: new Uint8Array(buffer) }), failed);
    };
    const input = document.querySelector('#file');
    input.addEventListener('change', () => take(input.files[0]));
    document.querySelector('#choose').addEventListener('keydown', event => {
      if (event.key === 'Enter' || event.key === ' ') input.click();
    });
    addEventListener('dragover', event => { event.preventDefault(); document.body.classList.add('dropping'); });
    addEventListener('dragleave', () => document.body.classList.remove('dropping'));
    addEventListener('drop', event => {
      event.preventDefault();
      document.body.classList.remove('dropping');
      take(event.dataTransfer.files[0]);
    });
  });
}

async function main() {
  if (!navigator.gpu) {
    status.dataset.error = '';
    status.textContent = 'This browser has no WebGPU, so the picture cannot be drawn. The terminal still starts and says so.';
  }
  const go = new Go();
  // The viewer is most of what the page downloads, so it starts at once,
  // and is compiled as it arrives, while the person chooses a profile.
  const [{ instance }, { BoobaTerminal, parseRendererFromURL }, profile] = await Promise.all([
    WebAssembly.instantiateStreaming(download('flamingo.wasm'), go.importObject),
    import('./booba/booba.js'),
    chosen(),
  ]);
  title.textContent = profile.name;
  document.title = `${profile.name} · flamingo`;
  loading.querySelector('label').textContent = 'Reading the profile';
  loading.querySelector('progress').removeAttribute('value');
  document.querySelector('#loading-percent').textContent = '';
  // The viewer takes the profile from here when it starts, and lets it go.
  globalThis.flamingoProfile = profile;
  go.argv = ['flamingo', profile.name];
  let ended = false;
  go.run(instance).then(() => {
    ended = true;
    if (!('error' in status.dataset)) status.textContent = 'The viewer has ended. Choose another profile to run it again.';
  }, failed);
  const terminal = new BoobaTerminal('terminal', { renderer: parseRendererFromURL() });
  await terminal.init();
  addEventListener('pagehide', () => terminal.dispose(), { once: true });
  terminal.connectWasm();
  terminal.focus();
  loading.hidden = true;
  if (navigator.gpu && !ended && !('error' in status.dataset)) {
    status.textContent = 'Running in this tab. The profile was read here and sent nowhere.';
  }
}
main().catch(failed);

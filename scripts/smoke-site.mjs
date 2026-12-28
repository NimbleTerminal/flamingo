// Run the viewer's browser build through booba's JS bridge in Node, as the
// page does: hand it a profile, start it, and read its terminal. Node has no
// WebGPU, so this checks what does not need one: the program takes the
// profile the page left, draws its screen, says plainly that there is no
// GPU, searches, and quits. The picture itself needs a browser.
//
//	node scripts/smoke-site.mjs            the sample
//	node scripts/smoke-site.mjs --bad      a file that is no profile
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import vm from 'node:vm';
import { setTimeout as delay } from 'node:timers/promises';

const bad = process.argv.includes('--bad');
vm.runInThisContext(await readFile('web/wasm_exec.js', 'utf8'));
const go = new Go();
let exitCode;
go.exit = code => { exitCode = code; };
let told;
globalThis.flamingoFailed = message => { told = message; };
const bytes = bad ? new TextEncoder().encode('{"not": "a profile"}') : new Uint8Array(await readFile('web/demos/sample.json'));
globalThis.flamingoProfile = { name: bad ? 'notes.json' : 'sample.json', bytes };
go.argv = ['flamingo', 'argument'];
const { instance } = await WebAssembly.instantiate(await readFile('web/demos/flamingo.wasm'), go.importObject);
const timeout = setTimeout(() => { console.error('timed out'); process.exit(1); }, 20000);
const running = go.run(instance);
try {
  if (bad) {
    await Promise.race([running, delay(5000)]);
    assert.equal(exitCode, 1, 'a file that is no profile ends the program with status 1');
    assert.match(told ?? '', /notes\.json: not a Firefox Profiler profile/, 'and the page is told why');
    console.log(`bad file: the page was told "${told}".`);
  } else {
    for (let n = 0; typeof globalThis.bubbletea_read !== 'function' && n < 100; n++) await delay(20);
    assert.equal(typeof globalThis.bubbletea_read, 'function', 'booba bridge installed');
    assert.equal(globalThis.flamingoProfile, undefined, 'the program took the profile and let the page\'s copy go');
    bubbletea_resize(140, 30);
    let output = '';
    const until = async test => {
      for (let n = 0; n < 200 && !test(); n++) {
        await delay(25);
        output += bubbletea_read();
      }
      return test();
    };
    assert.ok(await until(() => output.includes('q quit')), 'the screen is drawn, down to the keys');
    assert.ok(output.includes('sample.json'), 'the profile has the page\'s name for it');
    assert.ok(output.includes('3 threads'), 'the sample\'s three threads are counted');
    assert.ok(output.includes('waiting (by name)'), 'the legend names waiting');
    assert.ok(output.includes('gofmt'), 'the threads are named beside their rows');
    // No WebGPU here: the viewer must say so and keep running, not crash.
    assert.ok(await until(() => /no GPU/.test(output)), 'the viewer reports that there is no GPU');
    assert.equal(exitCode, undefined, 'still running without a GPU');
    // The search line is the program's own, with no clipboard module.
    output = '';
    bubbletea_write('/');
    assert.ok(await until(() => output.includes("art of a function's name")), 'the search line opens, its cursor on the hint\'s first letter');
    assert.ok(!output.includes('q quit'), 'in place of the keys');
    output = '';
    bubbletea_write('printer\r');
    // With no GPU the title keeps saying so, so the search's count does not
    // show here: Enter closing the line, and the keys coming back, does.
    assert.ok(await until(() => output.includes('q quit')), 'Enter closes the search line');
    bubbletea_write('q');
    await Promise.race([running, delay(5000)]);
    assert.equal(exitCode, 0, 'q quits cleanly');
    console.log('sample: took the profile, drew its screen, reported no GPU, searched, and quit.');
  }
} finally {
  clearTimeout(timeout);
}
process.exit(0);

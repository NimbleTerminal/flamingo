// Run the viewer's browser build through booba's JS bridge in Node, as the
// page does: hand it a profile, start it, and read its terminal. Node has no
// WebGPU, so this checks what does not need one: the program takes the
// profile the page left, draws its screen, says plainly that there is no
// GPU, searches, and quits. The picture itself needs a browser.
//
//	node scripts/smoke-site.mjs            the sample
//	node scripts/smoke-site.mjs --bad      a file that is no profile
//	node scripts/smoke-site.mjs --folded   folded stacks, which have no times
//	node scripts/smoke-site.mjs --compare  two profiles, compared
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import vm from 'node:vm';
import { setTimeout as delay } from 'node:timers/promises';

const bad = process.argv.includes('--bad');
const folded = process.argv.includes('--folded');
const compare = process.argv.includes('--compare');
vm.runInThisContext(await readFile('web/wasm_exec.js', 'utf8'));
const go = new Go();
let exitCode;
go.exit = code => { exitCode = code; };
let told;
globalThis.flamingoFailed = message => { told = message; };
const bytes = bad ? new TextEncoder().encode('{"not": "a profile"}')
  : folded ? new TextEncoder().encode('main;work;compute 42\nmain;work 8\nmain;wait;runtime.futex 100\n')
  : new Uint8Array(await readFile('web/demos/sample.json'));
globalThis.flamingoProfile = { name: bad ? 'notes.json' : folded ? 'stacks.folded' : 'sample.json', bytes };
go.argv = ['flamingo', 'argument'];
if (compare) {
  // Two are left as a list, and named on the command line.
  const stacks = text => new TextEncoder().encode(text);
  delete globalThis.flamingoProfile;
  globalThis.flamingoProfiles = [
    { name: 'before.folded', bytes: stacks('main;work 50\nmain;parse 50\n') },
    { name: 'after.folded', bytes: stacks('main;work 150\nmain;parse 50\n') },
  ];
  go.argv = ['flamingo', 'before', 'after'];
}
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
    if (!compare) assert.equal(globalThis.flamingoProfile, undefined, 'the program took the profile and let the page\'s copy go');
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
    if (compare) {
      assert.equal(globalThis.flamingoProfiles, undefined, 'the program took both profiles and let the page\'s copies go');
      assert.ok(output.includes('two profiles'), 'two profiles open as a comparison');
      assert.ok(output.includes('after.folded') && output.includes('before.folded'), 'both are named');
      assert.ok(output.includes('by share'), 'and the screen says it is shares that are compared');
      bubbletea_write('q');
      await Promise.race([running, delay(5000)]);
      assert.equal(exitCode, 0, 'q quits cleanly');
      console.log('two profiles: taken in order, opened as a comparison, and quit.');
      clearTimeout(timeout);
      process.exit(0);
    }
    if (folded) {
      // The format is told from the bytes, and a profile with no times
      // opens on the merged graph and says why.
      assert.ok(output.includes('stacks.folded'), 'the profile has the page\'s name for it');
      assert.ok(output.includes('merged flame graph'), 'folded stacks open on the merged flame graph');
      assert.ok(output.includes('samples (count)'), 'weighed by samples counted');
      assert.ok(output.includes('this file has no times'), 'and the screen says why there is no overview');
      bubbletea_write('q');
      await Promise.race([running, delay(5000)]);
      assert.equal(exitCode, 0, 'q quits cleanly');
      console.log('folded stacks: told from the bytes, opened on the merged graph, and quit.');
      clearTimeout(timeout);
      process.exit(0);
    }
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

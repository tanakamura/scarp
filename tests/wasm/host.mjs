// Runs modules of scarpc --emit=exe as a page would, with the few C functions the test programs call.
//   node host.mjs run MODULE     calls main; its result is the exit status, 42 is a trap, 43 an import not known here
//   node host.mjs module MODULE  checks the exports of module.scarp
import { readFileSync } from 'node:fs';
import assert from 'node:assert';

const [mode, path] = process.argv.slice(2);
const module = new WebAssembly.Module(readFileSync(path));
let memory, wide, out = [];
const view = () => new DataView(memory.buffer), pointer = p => wide ? BigInt(p) : Number(p);
class Exit { constructor(status) { this.status = status; } }

function text(at) {
  const bytes = new Uint8Array(memory.buffer), end = bytes.indexOf(0, Number(at));
  return Buffer.from(bytes.subarray(Number(at), end)).toString('latin1');
}
const put = s => { out.push(Buffer.from(s, 'latin1')); return s.length; };

function printf(format, at) {
  at = Number(at);
  const next = (size, read) => { at = (at + size - 1) & -size; const v = view()[read](at, true); at += size; return v; };
  return put(text(format).replace(/%([-0]*)(\d*)(?:\.(\d+))?(hh|h|ll|l|z)?([%diuxcsfg])/g, (_, flags, width, digits, size, kind) => {
    const long = size === 'll' || (size === 'l' || size === 'z') && wide, int = signed => next(long ? 8 : 4, (long ? 'getBig' : 'get') + (signed ? 'Int' : 'Uint') + (long ? 64 : 32));
    let s;
    if (kind === '%') return '%';
    if (kind === 'd' || kind === 'i') s = String(int(true));
    else if (kind === 'u') s = String(int(false));
    else if (kind === 'x') s = int(false).toString(16);
    else if (kind === 'c') s = String.fromCharCode(next(4, 'getUint32') & 255);
    else if (kind === 's') s = text(wide ? next(8, 'getBigUint64') : next(4, 'getUint32')).slice(0, digits === undefined ? undefined : +digits);
    else if (kind === 'f') s = next(8, 'getFloat64').toFixed(digits ?? 6);
    else throw new Error('printf %' + kind);
    return flags.includes('-') ? s.padEnd(+width) : s.padStart(+width, flags.includes('0') ? '0' : ' ');
  }));
}
let heap = 0;
const env = {
  printf, putchar: c => put(String.fromCharCode(c & 255)) && c, puts: s => put(text(s) + '\n'),
  malloc(size) { if (!heap) heap = memory.buffer.byteLength; const at = heap; heap = heap + Number(size) + 15 & -16; while (memory.buffer.byteLength < heap) memory.grow(wide ? 1n : 1); return pointer(at); },
  free() {}, exit(status) { throw new Exit(status); }, abort() { throw new WebAssembly.RuntimeError('abort'); },
  scarp_print_i64: v => { put(String(v)); }, scarp_print_u64: v => { put(String(BigInt.asUintN(64, v))); }, scarp_print_char: c => { put(String.fromCharCode(c & 255)); },
  scarp_newline: () => { put('\n'); }, scarp_exit(status) { throw new Exit(status); }, sqrt: Math.sqrt,
};

function start(imports) {
  const exports = new WebAssembly.Instance(module, { env: imports }).exports;
  memory = exports.memory;
  try { memory.grow(0); } catch { wide = true; }
  return exports;
}

if (mode === 'run') {
  const missing = WebAssembly.Module.imports(module).filter(i => !(i.name in env));
  if (missing.length) { console.error('no ' + missing.map(i => i.name)); process.exit(43); }
  let status;
  try { const { main } = start(env); status = main(1, pointer(0)); } catch (e) {
    if (e instanceof Exit) status = e.status;
    else if (e instanceof WebAssembly.RuntimeError) { console.error(String(e.stack)); status = 42; } else throw e;
  }
  process.stdout.write(Buffer.concat(out));
  process.exitCode = status & 255;
} else {
  const calls = [], imports = { report: (n, x) => calls.push([n, x]), twice: f => m.__indirect_function_table.get(f)(m.__indirect_function_table.get(f)(1)) };
  const m = start(imports);
  assert.deepEqual(WebAssembly.Module.imports(module).map(i => i.module + '.' + i.name).sort(), ['env.report', 'env.twice']);
  assert.deepEqual(Object.keys(m).sort(), ['__indirect_function_table', 'counter', 'deep', 'fails', 'heap', 'main', 'memory', 'run', 'table']);
  // Exported data is its address; what has a value has it before anything runs, and the rest is 0.
  const counter = Number(m.counter.value), table = Number(m.table.value);
  assert.equal(view().getInt32(counter, true), 42);
  assert.ok(new Uint8Array(memory.buffer, table, 100000).every(b => b === 0));
  m.run();
  assert.deepEqual(calls, [[1, 0.5], [2, 9]]);
  assert.equal(view().getInt32(counter, true), 43);
  assert.equal(new Uint8Array(memory.buffer)[table + 99999], 7);
  assert.equal(m.main(3), 4);
  // The heap begins after the data, aligned.
  const heap = Number(m.heap());
  assert.ok(heap >= table + 100000 && heap % 16 === 0 && heap <= memory.buffer.byteLength);
  // A stack that is too deep traps before it reaches data.
  assert.equal(m.deep(100), 100);
  assert.throws(() => m.deep(1 << 24), WebAssembly.RuntimeError);
  assert.equal(new Uint8Array(memory.buffer)[table + 99999], 7);
  // What a trap left of the stack is lost to the instance: another one.
  assert.throws(() => start(imports).fails(9), e => e instanceof WebAssembly.RuntimeError && /unreachable/.test(e.message) && /at root::pick /.test(e.stack));
}

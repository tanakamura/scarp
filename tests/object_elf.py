#!/usr/bin/env python3
"""-o writes the ELF relocatable itself without binutils, equivalent to as of the -S output."""
import argparse
from pathlib import Path
import struct
import subprocess
import tempfile

from no_binutils import wrap
from object_layout import corpus, run
from support import ROOT, BOOTSTRAP, program_entry

SHT = {'PROGBITS': 1, 'SYMTAB': 2, 'STRTAB': 3, 'RELA': 4, 'NOBITS': 8, 'NOTE': 7}
# name: (type, flags, link, info, entsize); alignment is checked against as.
SECTIONS = {'.text': (1, 6, None, 0, 0), '.rodata': (1, 2, None, 0, 0), '.data': (1, 3, None, 0, 0), '.bss': (8, 3, None, 0, 0),
            '.rela.text': (4, 0x40, '.symtab', '.text', 24),
            '.note.GNU-stack': (1, 0, None, 0, 0), '.symtab': (2, 0, '.strtab', None, 24),
            '.strtab': (3, 0, None, 0, 0), '.shstrtab': (3, 0, None, 0, 0)}
# Sections the direct object writes only when it has content: .data and .bss for the V a program defines.
OPTIONAL = {'.rela.text', '.data', '.bss'}
# A section as adds by itself; the direct object does not write it. as also adds .data and .bss when they are empty.
AS_ONLY = {'.note.gnu.property'}


def parse(path, strict):
    """Sections, symbols and relocations of an ELF64 x86-64 relocatable; strict checks the direct-output rules."""
    data = path.read_bytes()
    where = str(path)
    assert data[:16] == b'\x7fELF\x02\x01\x01\x00' + bytes(8), (where, data[:16])
    e_type, machine, version, entry, phoff, shoff, flags, ehsize, phentsize, phnum, shentsize, shnum, shstrndx = \
        struct.unpack_from('<HHIQQQIHHHHHH', data, 16)
    assert (e_type, machine, version, entry, phoff, flags, ehsize, phnum, shentsize) == (1, 62, 1, 0, 0, 0, 64, 0, 64), where
    assert shoff + shnum*64 <= len(data) and 0 < shstrndx < shnum, where
    headers = [struct.unpack_from('<IIQQQQIIQQ', data, shoff+i*64) for i in range(shnum)]
    assert headers[0] == (0,)*10, where

    def string(table, at):
        start = headers[table][4]
        end = data.index(b'\0', start+at)
        assert end < start + headers[table][5], (where, 'unterminated string')
        return data[start+at:end].decode()

    names = [string(shstrndx, h[0]) for h in headers]
    index = {n: i for i, n in enumerate(names) if i}
    assert len(index) == shnum - 1, (where, 'duplicate section names', names)
    if strict:
        assert set(index) - OPTIONAL == set(SECTIONS) - OPTIONAL, (where, sorted(index))
        assert data[headers[index['.shstrtab']][4]] == 0 and data[headers[index['.strtab']][4]] == 0, where
        spans = [(0, 64), (shoff, shoff+shnum*64)]
        for name, i in index.items():
            kind, sflags, addr, offset, size, link, info, align, entsize = headers[i][1:]
            want = SECTIONS[name]
            resolve = lambda v: index[v] if isinstance(v, str) else v
            assert (kind, sflags, entsize) == (want[0], want[1], want[4]), (where, name, headers[i])
            assert link == (resolve(want[2]) if want[2] else 0), (where, name, 'sh_link')
            if want[3] is not None:
                assert info == resolve(want[3]), (where, name, 'sh_info')
            assert addr == 0 and align and align & (align-1) == 0 and offset % align == 0, (where, name, headers[i])
            if name in ('.rela.text', '.symtab'):
                assert align == 8 and size % 24 == 0, (where, name)
            if name == '.note.GNU-stack':
                assert size == 0 and align == 1, where
            if name in ('.data', '.bss'):
                assert size, (where, name, 'written only when the program defines V')
            if size and kind != SHT['NOBITS']:
                spans.append((offset, offset+size))
        spans.sort()
        for (_, end), (start, _) in zip(spans, spans[1:]):
            assert end <= start, (where, 'overlapping file ranges', spans)
    content = lambda n: data[headers[index[n]][4]:headers[index[n]][4]+headers[index[n]][5]] if n in index and headers[index[n]][1] != SHT['NOBITS'] else b''
    symtab = headers[index['.symtab']]
    strtab = symtab[6]
    symbols = []
    for at in range(symtab[4], symtab[4]+symtab[5], 24):
        st_name, info, other, shndx, value, size = struct.unpack_from('<IBBHQQ', data, at)
        symbols.append({'name': string(strtab, st_name), 'bind': info >> 4, 'type': info & 15, 'other': other,
                        'section': names[shndx] if 0 < shndx < shnum else None, 'shndx': shndx, 'value': value, 'size': size})
    if strict:
        assert symbols[0] == {'name': '', 'bind': 0, 'type': 0, 'other': 0, 'section': None, 'shndx': 0, 'value': 0, 'size': 0}, where
        binds = [s['bind'] for s in symbols[1:]]
        first_global = 1 + binds.index(1) if 1 in binds else len(symbols)
        assert binds == sorted(binds) and set(binds) <= {0, 1}, (where, 'locals precede globals')
        assert symtab[7] == first_global, (where, 'symtab sh_info', symtab[7], first_global)
        named = [s['name'] for s in symbols if s['name']]
        assert len(named) == len(set(named)), (where, 'duplicate symbols')
        # A local function symbol names a function by its source path and spans it to the next one.
        functions = sorted((s['value'], s['size']) for s in symbols if s['bind'] == 0 and s['type'] == 2)
        for (start, size), following in zip(functions, [f[0] for f in functions[1:]] + [len(content('.text'))]):
            assert start + size == following, (where, 'function symbols span .text', start, size, following)
        for s in symbols[1:]:
            exported_data = (s['bind'], s['type']) == (1, 1) and s['section'] in ('.data', '.bss')
            assert s['other'] == 0 and (s['size'] == 0 or (s['bind'], s['type'], s['section']) == (0, 2, '.text') or exported_data), (where, s)
            assert not s['name'].startswith('.L'), (where, s)
            if s['type'] == 3:
                assert s['name'] == '' and s['bind'] == 0 and s['section'] in ('.rodata', '.data', '.bss') and s['value'] == 0, (where, s)
            elif s['section'] is None:
                assert (s['bind'], s['type'], s['value'], s['shndx']) == (1, 0, 0, 0), (where, s)
            elif not exported_data:
                assert s['type'] in (0, 2) and s['section'] in ('.text', '.rodata'), (where, s)
    relocations = []
    rela = content('.rela.text')
    if strict:
        assert '.rela.text' not in index or rela, (where, 'empty .rela.text')
    for at in range(0, len(rela), 24):
        offset, info, addend = struct.unpack_from('<QQq', rela, at)
        kind, symbol = info & 0xffffffff, info >> 32
        assert kind in (2, 4, 42) and 0 < symbol < len(symbols), (where, offset, kind, symbol)
        target = symbols[symbol]
        relocations.append((offset, kind, target['name'] or target['section'], addend))
        if strict:
            assert offset + 4 <= len(content('.text')), (where, offset)
            assert target['type'] == 3 or target['section'] is None or target['bind'] == 1, (where, target)
    if strict:
        assert [r[0] for r in relocations] == sorted({r[0] for r in relocations}), (where, 'r_offset ascending and unique')
    defined = sorted((s['name'], s['bind'], s['type'], s['section'], s['value'], s['size'] if s['type'] == 1 else 0)
                     for s in symbols if s['name'] and s['section'])
    undefined = sorted(s['name'] for s in symbols if s['name'] and s['section'] is None)
    sizes = {n: headers[index[n]][5] for n in ('.data', '.bss') if n in index and headers[index[n]][5]}
    return {'sections': set(index), 'text': content('.text'), 'rodata': content('.rodata'), 'data': content('.data'),
            'sizes': sizes, 'align': {n: headers[index[n]][8] for n in ('.text', '.rodata', '.data', '.bss') if n in sizes or n in ('.text', '.rodata') and n in index},
            'defined': defined, 'undefined': undefined, 'relocations': sorted(relocations)}


def compare(name, direct, assembled):
    left, right = parse(direct, True), parse(assembled, False)
    # as writes .data and .bss even when they are empty; the direct object only when they have content.
    assert right['sections'] - AS_ONLY - OPTIONAL == left['sections'] - OPTIONAL, (name, right['sections'])
    for key in ('text', 'rodata', 'data', 'sizes', 'align', 'defined', 'undefined', 'relocations'):
        assert left[key] == right[key], (name, key, left[key] if key not in ('text', 'rodata') else len(left[key]),
                                         right[key] if key not in ('text', 'rodata') else len(right[key]))
    return len(left['relocations'])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, default=BOOTSTRAP)
    compiler = parser.parse_args().compiler.resolve()
    with tempfile.TemporaryDirectory(prefix='object-elf-', dir=ROOT/'out') as td:
        work = Path(td)
        # A compiler given here may already be wrapped; wrapping again keeps the guard's own marker.
        compiler, marker = wrap(compiler, work/'no-binutils')
        programs, relocations = corpus(), 0
        assert len(programs) >= 60, len(programs)
        for number, program in enumerate(programs):
            name = f'{number:03}-{program.stem}'
            direct, assembly, assembled = work/(name+'.o'), work/(name+'.s'), work/(name+'.as.o')
            sources = [program_entry(program)]
            run(compiler, *sources, '-o', direct)
            run(compiler, *sources, '-S', '-o', assembly)
            assert not marker.exists(), (program, marker.read_text())
            run('as', '--64', '--fatal-warnings', assembly, '-o', assembled)
            result = subprocess.run(['readelf', '-aW', direct], capture_output=True)
            assert result.returncode == 0 and not result.stderr, (program, result.stderr.decode(errors='replace'))
            relocations += compare(program.relative_to(ROOT), direct, assembled)
            if program.name in ('coverage.scarp', 'scarp'):
                first = direct.read_bytes()
                for jobs in (1, 16, 1):
                    run(compiler, *sources, '-o', direct, '--jobs', jobs, '--no-cache')
                    assert direct.read_bytes() == first, (program, jobs, 'object bytes differ between runs')
        # Publication: a failed build keeps the old object, and the output may not alias the input.
        entry = work/'publish.scarp'
        entry.write_text('unit failure\n\nF main() -> i32 export "main":\n\tret 0\n')
        published = work/'publish.o'
        run(compiler, entry, '-o', published)
        kept = published.read_bytes()
        entry.write_text('unit failure\n\nF main() -> i32 export "main":\n\tret false\n')
        assert subprocess.run([compiler, entry, '-o', published], capture_output=True).returncode != 0
        assert published.read_bytes() == kept
        source = entry.read_text()
        assert subprocess.run([compiler, entry, '-o', entry], capture_output=True).returncode != 0
        assert entry.read_text() == source
        assert not marker.exists(), marker.read_text()
    print(f'object elf: {len(programs)} programs written as ELF without binutils ({relocations} relocations), equal to as of -S')


if __name__ == '__main__':
    main()

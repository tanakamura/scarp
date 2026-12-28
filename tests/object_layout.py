#!/usr/bin/env python3
"""-S encodes and lays out .text itself; as of it only adds relocations and is equivalent to as of the spellings."""
import argparse
from pathlib import Path
import re
import struct
import subprocess
import tempfile

from support import ROOT, BOOTSTRAP, program_entry

DIRECTIVES = re.compile(r'(\.intel_syntax noprefix|\.text|\.section \.rodata|\.data|\.bss|\.section \.note\.GNU-stack,"",@progbits'
                        r'|\.p2align \d+|\.globl [\w.$]+|\.type [\w.$]+,@function|\.type [\w.$]+,@object|\.size [\w.$]+, \d+|\.set "[\w:]+", [\w.$]+|\.type "[\w:]+",@function)')
LABEL = re.compile(r'[\w.$]+:')
DATA = re.compile(r'  (\.quad \d+|\.byte \d+(,\d+)*|\.zero \d+)')
SECTION_LINES = ('.text', '.section .rodata', '.data', '.bss')
INSTRUCTION = re.compile(r'  (?P<encoding>\S.*?) # (?P<instruction>\S.*)')
BYTES = re.compile(r'\.byte 0x[0-9a-f]{2}(,0x[0-9a-f]{2})*')
RELOC = re.compile(r'\.reloc \., R_X86_64_(?P<type>PC32|PLT32|REX_GOTPCRELX), (?P<target>[\w.$]+)-(?P<n>\d+)')
REGISTERS = re.compile(r'r([abcd]x|[sd]i|[sb]p|\d+)')


def run(*args, **kw):
    result = subprocess.run(list(map(str, args)), cwd=ROOT, capture_output=True, timeout=300, **kw)
    assert result.returncode == 0, (args, result.stderr.decode(errors='replace')[-3000:])
    return result.stdout


def split_assembly(name, text):
    """Check the line grammar and layout; return the reference text, instruction spellings and .text bytes."""
    lines, labels, section = text.split('\n'), {}, None
    for line in lines:
        if line in SECTION_LINES or line.startswith('.section .note'):
            section = line
        elif LABEL.fullmatch(line):
            labels[line[:-1]] = section
    reference, spellings, code, section = [], [], bytearray(), None
    for number, line in enumerate(lines, 1):
        where = f'{name}:{number}: {line!r}'
        if line == '' or DIRECTIVES.fullmatch(line) or LABEL.fullmatch(line):
            if line in SECTION_LINES or line.startswith('.section .note'):
                section = line
            if section == '.text' and line.startswith('.p2align '):
                # The compiler's own padding already aligns the offset: as adds nothing.
                assert len(code) % (1 << int(line.split()[1])) == 0, (where, len(code))
            assert not (reference and reference[-1] == '<padding>') or line.startswith('.p2align '), where
            if reference and reference[-1] == '<padding>':
                reference.pop()
            reference.append(line)
            continue
        if DATA.fullmatch(line):
            # .quad only in .rodata, .zero only in .bss, .byte in .rodata and .data.
            assert section == {'.quad': '.section .rodata', '.zero': '.bss'}.get(line.split()[0], section), where
            assert section in ('.section .rodata', '.data', '.bss'), where
            reference.append(line)
            continue
        m = INSTRUCTION.fullmatch(line)
        assert m and section == '.text', where
        statements, instruction = m['encoding'].split('; '), m['instruction']
        if instruction == 'padding':
            assert len(statements) == 1 and BYTES.fullmatch(statements[0]), where
            code += bytes(int(b, 16) for b in statements[0][6:].split(','))
            reference.append('<padding>')
            continue
        start, index = len(code), 0
        fields = []
        while index < len(statements):
            statement = statements[index]
            reloc = RELOC.fullmatch(statement)
            if reloc:
                assert statements[index+1:index+2] == ['.long 0'], where
                target = reloc['target']
                assert re.search(r'(?<![\w.$])'+re.escape(target)+r'(?![\w.$])', instruction), where
                assert labels.get(target) != '.text', (where, 'same-section reference left to the assembler')
                branch = instruction.split()[0] in ('call', 'jmp')
                if reloc['type'] == 'PLT32':
                    assert branch and target not in labels, where
                elif reloc['type'] == 'REX_GOTPCRELX':
                    # The address of a symbol outside the object, read from its GOT entry.
                    assert target not in labels and re.fullmatch(r'mov r\w+, (QWORD PTR )?\[rip\+' + re.escape(target) + r'@GOTPCREL\]', instruction), where
                else:
                    assert not (branch and target not in labels), (where, 'external call/jmp needs PLT32')
                fields.append((len(code), int(reloc['n'])))
                code += bytes(4)
                index += 2
                continue
            assert BYTES.fullmatch(statement), where
            code += bytes(int(b, 16) for b in statement[6:].split(','))
            index += 1
        for at, n in fields:
            assert at + n == len(code), (where, 'N must reach the end of the instruction')
        words = instruction.split()
        mnemonic, operands = words[0], ' '.join(words[1:])
        if (mnemonic == 'call' or mnemonic.startswith('j')) and not REGISTERS.fullmatch(operands):
            opcode = code[start:len(code)-4]
            if mnemonic != 'call' and len(code) - start == 2:
                assert code[start] == 0xeb or code[start] & 0xf0 == 0x70, (where, 'a short branch is rel8')
            else:
                assert opcode in (b'\xe9', b'\xe8') or (len(opcode) == 2 and opcode[0] == 0x0f and opcode[1] & 0xf0 == 0x80), (where, 'a long branch is rel32')
        assert not instruction.startswith('.'), where
        reference.append('  '+instruction)
        spellings.append(' '.join(words[:2]) if mnemonic == 'rep' else mnemonic)
    return '\n'.join(reference), spellings, bytes(code)


def elf(path):
    data = path.read_bytes()
    assert data[:4] == b'\x7fELF' and data[4] == 2 and struct.unpack_from('<HH', data, 16) == (1, 62), path
    shoff, = struct.unpack_from('<Q', data, 40)
    shentsize, shnum, shstrndx = struct.unpack_from('<HHH', data, 58)
    headers = [struct.unpack_from('<IIQQQQIIQQ', data, shoff+i*shentsize) for i in range(shnum)]
    names = headers[shstrndx]
    name = lambda table, at: data[table+at:data.index(b'\0', table+at)].decode()
    sections = [(name(names[4], h[0]), h) for h in headers]
    by_name = {n: h for n, h in sections}
    symtab = by_name['.symtab']
    strtab = headers[symtab[6]][4]
    symbols = []
    for at in range(symtab[4], symtab[4]+symtab[5], 24):
        st_name, info, _, shndx, value, _ = struct.unpack_from('<IBBHQQ', data, at)
        symbols.append({'name': name(strtab, st_name), 'bind': info >> 4, 'type': info & 15,
                        'section': sections[shndx][0] if 0 < shndx < len(sections) else None, 'value': value})
    relocations = {}
    for n, h in sections:
        if h[1] == 4:
            assert n == '.rela.text', (path, n)
            for at in range(h[4], h[4]+h[5], 24):
                offset, info, addend = struct.unpack_from('<QQq', data, at)
                relocations[offset] = (info & 0xffffffff, symbols[info >> 32], addend)
    content = lambda n: data[by_name[n][4]:by_name[n][4]+by_name[n][5]] if n in by_name and by_name[n][1] != 8 else b''
    return {'symbols': symbols, 'relocations': relocations, 'text_size': by_name['.text'][5],
            'text': content('.text'), 'rodata': content('.rodata'), 'data': content('.data'),
            'bss': by_name['.bss'][5] if '.bss' in by_name else 0,
            'sections': sorted((n, h[8]) for n, h in sections if n and h[1] != 4)}


def normalize(path):
    """Instruction text with branch/rip targets as instruction indices, .rodata offsets or external symbols."""
    info = elf(path)
    listing = run('objdump', '-d', '-w', '-M', 'intel', '--no-show-raw-insn', '-j', '.text', path).decode()
    rows = [(int(m[1], 16), m[2].strip()) for m in re.finditer(r'^\s*([0-9a-f]+):\t(.*)$', listing, re.M)]
    ends = [address for address, _ in rows[1:]] + [info['text_size']]
    kept = [i for i, (_, text) in enumerate(rows) if 'nop' not in text and text != 'xchg   ax,ax']
    index_at = {}
    for i in reversed(range(len(rows))):
        index_at[rows[i][0]] = kept.index(i) if i in kept else index_at.get(ends[i], len(kept))

    def place(section, value):
        if section == '.text':
            assert value in index_at, (path, f'.text+{value:#x} is not an instruction start')
            return f'@{index_at[value]}'
        return f'{section}+{value}'

    out = []
    for i in kept:
        address, text = rows[i]
        end = ends[i]
        target = None
        for offset in range(address, end):
            if offset in info['relocations']:
                kind, symbol, addend = info['relocations'][offset]
                bias = addend + (end - offset)
                if symbol['section']:
                    target = place(symbol['section'], symbol['value'] + bias)
                else:
                    target = f'{symbol["name"]}:{kind}:{bias}'
        comment = re.search(r'#\s*([0-9a-f]+)', text)
        text = re.sub(r'\s*#.*$', '', re.sub(r'\s*<[^>]*>', '', text))
        mnemonic, _, operands = text.partition(' ')
        operands = operands.strip()
        if '[rip+' in operands:
            assert target or comment, (path, text)
            operands = re.sub(r'\[rip\+0x[0-9a-f]+\]', '[rip+' + (target or place('.text', int(comment[1], 16))) + ']', operands)
        elif mnemonic in ('call', 'jmp') or mnemonic.startswith('j'):
            if re.fullmatch(r'[0-9a-f]+', operands):
                operands = target or place('.text', int(operands, 16))
        operands = re.sub(r'\+0x0\]', ']', operands)
        out.append(('mov' if mnemonic == 'movabs' else mnemonic) + ' ' + operands.replace(' ', ''))
    symbols = sorted((s['name'], s['bind'], s['type'], s['section'],
                      place(s['section'], s['value']) if s['section'] == '.text' else s['value'])
                     for s in info['symbols'] if s['name'] and s['type'] not in (3, 4)
                     # as adds an undefined _GLOBAL_OFFSET_TABLE_ to a source that names @GOTPCREL; ld needs no such
                     # symbol for R_X86_64_REX_GOTPCRELX, and the object scarpc writes has none.
                     and s['name'] != '_GLOBAL_OFFSET_TABLE_')
    return {'text': out, 'symbols': symbols, 'rodata': info['rodata'], 'data': info['data'], 'bss': info['bss'],
            'sections': info['sections'], 'code': info['text']}


def compare(name, work, encoded_s, reference_text, code):
    reference_s = work/(name+'.reference.s')
    reference_s.write_text(reference_text)
    objects = []
    for source in (encoded_s, reference_s):
        objects.append(source.with_suffix('.o'))
        run('as', '--64', '--fatal-warnings', source, '-o', objects[-1])
    encoded, reference = (normalize(o) for o in objects)
    for key in ('sections', 'symbols', 'rodata', 'data', 'bss'):
        assert encoded[key] == reference[key], (name, key, encoded[key], reference[key])
    # The compiler's layout is final: as only fills relocation fields, which stay zero in .text.
    assert encoded['code'] == code, (name, 'assembled .text differs from the bytes laid out in -S')
    assert len(encoded['text']) == len(reference['text']), (name, len(encoded['text']), len(reference['text']))
    for index, (left, right) in enumerate(zip(encoded['text'], reference['text'])):
        assert left == right, (name, index, left, right)
    return objects[0], len(encoded['text'])


def corpus():
    """Programs: single files, and program directories named by their entry file."""
    programs = [ROOT/'tests/data/object_output/coverage.scarp', ROOT/'examples/clox/scarp',
                *sorted((ROOT/'tests/data/optimization').glob('*.scarp')),
                *sorted(p.parent for p in (ROOT/'examples').glob('*/main.scarp')), ROOT/'examples/json/scarp',
                *sorted((ROOT/'examples/porting').glob('*.scarp')),
                *(ROOT/name for name in ('examples/cleanup.scarp', 'examples/exports.scarp', 'examples/defer.scarp', 'examples/types.scarp'))]
    programs += [p for p in sorted((ROOT/'examples/specs').glob('*/ok-*.scarp')) if '# Kind: program' in p.read_text()]
    return list(dict.fromkeys(programs))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, default=BOOTSTRAP)
    compiler = parser.parse_args().compiler.resolve()
    seen, instructions = set(), 0
    with tempfile.TemporaryDirectory(prefix='object-layout-', dir=ROOT/'out') as td:
        work = Path(td)
        programs = corpus()
        assert len(programs) >= 60, len(programs)
        for index, program in enumerate(programs):
            name = f'{index:03}-{program.stem}'
            encoded_s = work/(name+'.s')
            run(compiler, program_entry(program), '-S', '-o', encoded_s)
            text = encoded_s.read_text()
            reference_text, spellings, code = split_assembly(program.relative_to(ROOT), text)
            seen.update(spellings)
            _, count = compare(name, work, encoded_s, reference_text, code)
            instructions += count
            if program.name in ('coverage.scarp', 'scarp'):
                for jobs in (1, 16):
                    run(compiler, program_entry(program), '-S', '-o', work/'jobs.s', '--jobs', jobs)
                    assert (work/'jobs.s').read_text() == text, (program, jobs)
    print(f'object layout: {len(programs)} programs, {instructions} instructions, {len(seen)} opcodes '
          'encoded and laid out by the compiler, equivalent to as of their spelling')


if __name__ == '__main__':
    main()

#!/usr/bin/env python3
"""Run examples/specs against normative expectations, without implementation exemptions."""
import argparse
from datetime import datetime, timezone
import hashlib
import json
from pathlib import Path
import re
import resource
import subprocess
import tempfile
from urllib.parse import unquote

from support import ROOT, BOOTSTRAP

NUMBERED = re.compile(r'(ok|ng)-(0|[1-9][0-9]*)\.scarp\Z')
FIELDS = ('Spec', 'Kind', 'Expect', 'Syntax', 'Tags', 'Focus', 'Pair', 'Companion')
KINDS = ('program', 'fragment', 'fixture-entry', 'fixture-fragment')


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def spec_sections(root=ROOT):
    owners = {}
    for path in (root/'docs/language_spec').glob('*.md'):
        text = path.read_text()
        headings = list(re.finditer(r'^## (SPEC-[\w-]+): ([^\n]+)$', text, re.M))
        for index, heading in enumerate(headings):
            id = heading[1]
            if id in owners:
                raise ValueError(f'duplicate specification ID: {id}')
            end = headings[index+1].start() if index+1 < len(headings) else len(text)
            owners[id] = {'path': path, 'body': text[heading.start():end],
                          'anchored': text[:heading.start()].rstrip().endswith(f'<a id="{id.lower()}"></a>')}
    return owners


def companion_path(example):
    name = example['metadata'].get('Companion')
    return (example['path'].parent/name).resolve() if name else None


def load_examples(root=ROOT):
    corpus = root/'examples/specs'
    owners = spec_sections(root)
    examples = []
    for path in sorted(corpus.rglob('*.scarp')):
        meta = {}
        for line in path.read_text().splitlines():
            if line and not line.startswith('#'):
                break
            m = re.fullmatch(r'# ('+'|'.join(FIELDS)+r'): (.+)', line)
            if m:
                if m[1] in meta:
                    raise ValueError(f'{path}: repeated {m[1]}')
                meta[m[1]] = m[2]
        required = {'Spec', 'Kind', 'Syntax', 'Tags', 'Focus'}
        if not required <= meta.keys():
            raise ValueError(f'{path}: missing metadata {required-meta.keys()}')
        if meta['Kind'] not in KINDS or meta['Syntax'] not in ('accept', 'reject'):
            raise ValueError(f'{path}: invalid Kind/Syntax')
        if not re.fullmatch(r'[a-z][a-z0-9_-]*(, [a-z][a-z0-9_-]*)*', meta['Tags']):
            raise ValueError(f'{path}: invalid Tags')
        relative = path.relative_to(corpus)
        if meta['Spec'] not in owners or owners[meta['Spec']]['path'].stem != relative.parts[0]:
            raise ValueError(f'{path}: directory must match the SPEC owner document')
        name = NUMBERED.fullmatch(path.name)
        fixture = meta['Kind'].startswith('fixture-')
        if fixture:
            if name or any(field in meta for field in ('Expect', 'Pair', 'Companion')):
                raise ValueError(f'{path}: fixture is a dependency, not a numbered case')
        else:
            if not name or len(relative.parts) != 2:
                raise ValueError(f'{path}: expected <spec-name>/{{ok,ng}}-<number>.scarp')
            expected = meta.get('Expect')
            allowed = ('run', 'check') if name[1] == 'ok' else ('reject', 'trap')
            if expected not in allowed:
                raise ValueError(f'{path}: prefix disagrees with Expect')
            if meta['Kind'] == 'fragment' and expected not in ('check', 'reject'):
                raise ValueError(f'{path}: only complete programs can run or trap')
            if meta['Syntax'] == 'reject' and expected != 'reject':
                raise ValueError(f'{path}: a syntax-invalid case must expect rejection')
            if 'Pair' in meta:
                pair = path.parent/meta['Pair']
                other = NUMBERED.fullmatch(meta['Pair'])
                if not other or other[1] == name[1] or not pair.is_file():
                    raise ValueError(f'{path}: Pair must name an opposite-prefix case in the same directory')
            if 'Companion' in meta:
                companion = (path.parent/meta['Companion']).resolve()
                if (meta['Kind'] != 'program' or expected not in ('run', 'trap')
                        or not companion.is_relative_to(path.parent.resolve())
                        or companion.suffix != '.c' or not companion.is_file()):
                    raise ValueError(f'{path}: Companion must be a local C source for an executable case')
        examples.append({'id': relative.with_suffix('').as_posix(), 'path': path,
                         'metadata': meta, 'fixture': fixture})
    if not examples:
        raise ValueError('empty specification corpus')
    for folder in {e['path'].parent for e in examples if not e['fixture']}:
        for prefix in ('ok', 'ng'):
            numbers = sorted(int(NUMBERED.fullmatch(e['path'].name)[2]) for e in examples
                             if e['path'].parent == folder and not e['fixture'] and e['path'].name.startswith(prefix+'-'))
            if numbers and numbers != list(range(numbers[-1]+1)):
                raise ValueError(f'{folder}: {prefix} numbering must start at 0 with no gaps')
    return examples


def local_links(text, source):
    for target in re.findall(r'\[[^\]\n]*\]\(([^\s)]+)\)', text):
        if re.match(r'[a-z]+:', target):
            continue
        file, _, anchor = unquote(target).partition('#')
        yield ((source.parent/file).resolve() if file else source.resolve()), anchor


def validate_references(examples, root=ROOT):
    """Check the catalogue and canonical rule backlinks without compiling source."""
    catalogue = root/'examples/specs/README.md'
    text = catalogue.read_text()
    owners = spec_sections(root)
    cases = {e['id']: e for e in examples if not e['fixture']}
    rules = {e['metadata']['Spec'] for e in cases.values()}
    seen = set()
    sections = list(re.finditer(r'^### (SPEC-[\w-]+): [^\n]+$', text, re.M))
    indexed_rules = set()
    row_pattern = re.compile(r'^\| \[([^\]]+)\]\(([^)]+)\) \| ([^|]+) \| ([^|]+) \| (.*?) \|$', re.M)
    for index, heading in enumerate(sections):
        id = heading[1]
        if id not in rules or id in indexed_rules:
            raise ValueError(f'{catalogue}: stale or duplicate rule section {id}')
        indexed_rules.add(id)
        if not owners[id]['anchored']:
            raise ValueError(f'{owners[id]["path"]}: missing/misplaced canonical rule anchor for {id}')
        end = sections[index+1].start() if index+1 < len(sections) else len(text)
        body = text[heading.start():end]
        if text.count(f'<a id="{id.lower()}"></a>') != 1:
            raise ValueError(f'{catalogue}: missing/duplicate anchor for {id}')
        if (owners[id]['path'].resolve(), id.lower()) not in set(local_links(body, catalogue)):
            raise ValueError(f'{catalogue}: missing canonical rule link for {id}')
        for row in row_pattern.finditer(body):
            case, target, kind, expected, focus = row.groups()
            if case not in cases:
                raise ValueError(f'{catalogue}: stale case row {case}')
            if case in seen:
                raise ValueError(f'{catalogue}: duplicate case row {case}')
            seen.add(case)
            example = cases[case]; meta = example['metadata']
            if meta['Spec'] != id:
                raise ValueError(f'{catalogue}: {case} indexed under wrong rule {id}')
            if (catalogue.parent/unquote(target)).resolve() != example['path'].resolve():
                raise ValueError(f'{catalogue}: wrong source link for {case}')
            if (kind.strip(), expected.strip(), focus.strip()) != (
                    meta['Kind'], meta['Expect'], meta['Focus'].replace('|', '\\|')):
                raise ValueError(f'{catalogue}: stale metadata for {case}')
    if missing := set(cases)-seen:
        raise ValueError(f'{catalogue}: cases not indexed: {sorted(missing)}')
    if indexed_rules != rules:
        raise ValueError(f'{catalogue}: missing rule sections {sorted(rules-indexed_rules)}')
    for id in rules:
        owner = owners[id]
        target = (catalogue.resolve(), id.lower())
        if target not in set(local_links(owner['body'], owner['path'])):
            raise ValueError(f'{owner["path"]}: missing example backlink in {id}')
    counts = (len(cases), sum(e['fixture'] for e in examples), len(rules))
    expected_counts = f'Primary cases: **{counts[0]}**; supporting module files: **{counts[1]}**; selected SPEC rules: **{counts[2]}**.'
    if expected_counts not in text:
        raise ValueError(f'{catalogue}: stale catalogue counts; expected {expected_counts}')


def invoke(phase, argv):
    def no_core():
        resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
    try:
        p = subprocess.run(list(map(str, argv)), cwd=ROOT, capture_output=True,
                           timeout=30, preexec_fn=no_core)
        return {'phase': phase, 'argv': list(map(str, argv)), 'returncode': p.returncode,
                'stdout': p.stdout.decode(errors='replace'), 'stderr': p.stderr.decode(errors='replace')}
    except (OSError, subprocess.TimeoutExpired) as error:
        return {'phase': phase, 'argv': list(map(str, argv)), 'returncode': None,
                'stdout': '', 'stderr': str(error)}


def compiler_case(example, compiler, work):
    meta = example['metadata']
    src = example['path']
    expected = meta['Expect']
    steps = [invoke('check', [compiler, 'check', src, '--diagnostic-format=json'])]
    rc = steps[-1]['returncode']
    if rc != 0:
        observed = 'reject' if rc == 1 else 'check-error'
    elif expected in ('check', 'reject'):
        observed = 'check'
    else:
        for phase, argv in (
            ('compile', [compiler, src, '-o', work/'main.o', '--no-cache']),
            ('link', ['cc', '-std=c11', '-O2', '-no-pie', work/'main.o',
                      *([companion_path(example)] if companion_path(example) else []), '-o', work/'main']),
            ('run', [work/'main']),
        ):
            steps.append(invoke(phase, argv))
            rc = steps[-1]['returncode']
            if rc != 0:
                observed = ('trap' if phase == 'run' and rc is not None and expected == 'trap'
                            else phase+'-error')
                break
        else:
            observed = 'run'
    return {'expected': expected, 'observed': observed,
            'matches': expected == observed, 'commands': steps}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument('--compiler', type=Path, help='exact compiler executable; default out/scarpc')
    mode.add_argument('--validate-only', action='store_true', help='validate metadata, numbering, index and rule backlinks without a compiler')
    parser.add_argument('--case', action='append', default=[], help='select a primary case ID, e.g. values-and-storage/ng-0 (repeatable)')
    parser.add_argument('--report', type=Path, help='write JSON outcomes, source hashes, commands and diagnostics')
    args = parser.parse_args()
    try:
        examples = load_examples()
        validate_references(examples)
    except (ValueError, OSError) as error:
        parser.error(str(error))
    cases = [e for e in examples if not e['fixture']]
    if args.case:
        selected = set(args.case)
        unknown = selected-{e['id'] for e in cases}
        if unknown:
            parser.error(f'unknown case IDs: {sorted(unknown)}')
        cases = [e for e in cases if e['id'] in selected]
    report = {'version': 1, 'checked_utc': datetime.now(timezone.utc).isoformat(),
              'mode': 'metadata' if args.validate_only else 'compiler',
              'source_sha256': {str(path.relative_to(ROOT)): digest(path) for path in sorted(
                  {e['path'] for e in examples} | {companion_path(e) for e in examples if companion_path(e)})},
              'results': []}
    if not args.validate_only:
        tool = (args.compiler or BOOTSTRAP).resolve()
        if not tool.is_file():
            parser.error(f'tool does not exist: {tool}')
        report['tool'] = {'path': str(tool), 'sha256': digest(tool)}
        (ROOT/'out').mkdir(exist_ok=True)
        selected_examples = cases
        with tempfile.TemporaryDirectory(prefix='spec-examples-', dir=ROOT/'out') as td:
            for index, example in enumerate(selected_examples):
                work = Path(td)/str(index); work.mkdir()
                result = compiler_case(example, tool, work)
                result.update(case=example['id'], source=str(example['path'].relative_to(ROOT)),
                              spec=example['metadata']['Spec'], kind=example['metadata']['Kind'])
                report['results'].append(result)
                if not result['matches']:
                    print(f"MISMATCH {example['id']} [{result['spec']}]: expected {result['expected']}, observed {result['observed']}")
        if digest(tool) != report['tool']['sha256']:
            parser.error('tool executable changed during the run')
    failures = sum(not r['matches'] for r in report['results'])
    report['summary'] = {'primary_cases': len(cases), 'dependencies': sum(e['fixture'] for e in examples),
                         'companions': len({companion_path(e) for e in cases if companion_path(e)}),
                         'checked': len(report['results']), 'mismatches': failures}
    if args.report:
        args.report.parent.mkdir(parents=True, exist_ok=True)
        args.report.write_text(json.dumps(report, indent=2)+'\n')
    print('spec examples: '+json.dumps(report['summary'])+'; mode='+report['mode'])
    return bool(failures)


if __name__ == '__main__':
    raise SystemExit(main())

#!/usr/bin/env python3
"""Check and execute the target-specific recipes with the spec-case runner."""
import argparse
import json
from pathlib import Path
import re
import tempfile

from spec_examples import compiler_case, FIELDS, local_links, spec_sections
from support import ROOT, BOOTSTRAP


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--compiler', type=Path, default=BOOTSTRAP)
    args = parser.parse_args()
    corpus = ROOT/'examples/porting'
    catalogue = corpus/'README.md'
    indexed = {p for p, _ in local_links(catalogue.read_text(), catalogue)}
    owners = spec_sections()
    cases = []
    for path in sorted(corpus.glob('*.scarp')):
        meta = dict(re.findall(r'^# ('+'|'.join(FIELDS)+r'): (.+)$', path.read_text(), re.M))
        assert {'Spec', 'Kind', 'Expect', 'Syntax', 'Tags', 'Focus'} <= meta.keys(), path
        assert meta['Spec'] in owners, path
        assert (meta['Kind'], meta['Expect'], meta['Syntax']) == ('program', 'run', 'accept'), path
        assert path.resolve() in indexed, f'{path}: missing catalogue link'
        if 'Companion' in meta:
            companion = path.parent/meta['Companion']
            assert companion.is_file() and companion.parent == corpus and companion.suffix == '.c', path
        cases.append({'path': path, 'metadata': meta})
    assert cases, 'empty guide corpus'
    (ROOT/'out').mkdir(exist_ok=True)
    results = []
    with tempfile.TemporaryDirectory(prefix='porting-examples-', dir=ROOT/'out') as td:
        for index, case in enumerate(cases):
            work = Path(td)/str(index); work.mkdir()
            result = compiler_case(case, args.compiler.resolve(), work)
            result['source'] = str(case['path'].relative_to(ROOT))
            results.append(result)
            if not result['matches']:
                print(json.dumps(result, indent=2))
    report = ROOT/'out/porting-examples.json'
    report.write_text(json.dumps(results, indent=2)+'\n')
    failures = sum(not result['matches'] for result in results)
    print(f'porting examples: {len(results)} checked, {failures} failures; {report.relative_to(ROOT)}')
    return bool(failures)


if __name__ == '__main__':
    raise SystemExit(main())

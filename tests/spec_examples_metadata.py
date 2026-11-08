#!/usr/bin/env python3
"""Regression checks for catalogue/rule synchronization."""
from pathlib import Path
import tempfile
import unittest

from spec_examples import load_examples, validate_references

SPEC = 'SPEC-values-access'


class ReferenceChecks(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix='spec-reference-test-')
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.owner = self.root/'docs/language_spec/values-and-storage.md'
        self.catalogue = self.root/'examples/specs/README.md'
        self.owner.parent.mkdir(parents=True)
        self.catalogue.parent.mkdir(parents=True)
        self.owner.write_text(f'''# Values

<a id="{SPEC.lower()}"></a>

## {SPEC}: Access

**Examples**: [Cases](../../examples/specs/README.md#{SPEC.lower()}).
''')
        self.rows = []
        for name, expect in (('ok-0', 'run'), ('ng-0', 'reject')):
            p = self.catalogue.parent/'values-and-storage'/(name+'.scarp')
            p.parent.mkdir(exist_ok=True)
            p.write_text(f'''# Spec: {SPEC}
# Kind: program
# Expect: {expect}
# Syntax: accept
# Tags: storage
# Focus: {name} focus.

unit spec_example

F main() -> i32 export "main":
	ret 0
''')
            self.rows.append(f'| [values-and-storage/{name}](values-and-storage/{name}.scarp) | program | {expect} | {name} focus. |')
        self.catalogue.write_text(f'''# Examples

Primary cases: **2**; supporting module files: **0**; selected SPEC rules: **1**.

<a id="{SPEC.lower()}"></a>

### {SPEC}: Access

Canonical rule: [{SPEC}](../../docs/language_spec/values-and-storage.md#{SPEC.lower()}).

| Case | Kind | Expected | Focus |
|---|---|---|---|
'''+ '\n'.join(self.rows)+'\n')

    def validate(self):
        validate_references(load_examples(self.root), self.root)

    def test_matching_catalogue_and_owner(self):
        self.validate()

    def test_catalogue_drift_is_rejected(self):
        original = self.catalogue.read_text()
        changes = (
            ('omitted case', lambda s: s.replace(self.rows[0]+'\n', ''), 'not indexed'),
            ('duplicate case', lambda s: s+self.rows[0]+'\n', 'duplicate case'),
            ('stale case', lambda s: s.replace('[values-and-storage/ok-0]', '[values-and-storage/ok-99]'), 'stale case'),
            ('wrong source', lambda s: s.replace('(values-and-storage/ok-0.scarp)', '(values-and-storage/ng-0.scarp)'), 'wrong source'),
            ('wrong kind', lambda s: s.replace('| program | run |', '| fragment | run |'), 'stale metadata'),
            ('wrong expectation', lambda s: s.replace('| program | run |', '| program | check |'), 'stale metadata'),
            ('wrong focus', lambda s: s.replace('| ok-0 focus. |', '| stale focus. |'), 'stale metadata'),
            ('missing anchor', lambda s: s.replace(f'<a id="{SPEC.lower()}"></a>', ''), 'anchor'),
            ('wrong canonical link', lambda s: s.replace('.md#spec-values-access', '.md#wrong-rule'), 'canonical rule link'),
            ('wrong rule section', lambda s: s.replace(f'### {SPEC}:', '### SPEC-values-copy:'), 'rule section'),
            ('stale counts', lambda s: s.replace('Primary cases: **2**', 'Primary cases: **3**'), 'counts'),
        )
        for label, change, error in changes:
            with self.subTest(label=label):
                self.catalogue.write_text(change(original))
                with self.assertRaisesRegex(ValueError, error):
                    self.validate()
        self.catalogue.write_text(original)

    def test_missing_backlink_is_rejected(self):
        s = self.owner.read_text().replace('README.md#spec-values-access', 'README.md#wrong-rule')
        self.owner.write_text(s)
        with self.assertRaisesRegex(ValueError, 'missing example backlink'):
            self.validate()

    def test_missing_spec_anchor_is_rejected(self):
        self.owner.write_text(self.owner.read_text().replace(f'<a id="{SPEC.lower()}"></a>', ''))
        with self.assertRaisesRegex(ValueError, 'canonical rule anchor'):
            self.validate()

    def test_link_in_another_spec_section_does_not_satisfy_backlink(self):
        self.owner.write_text(f'''# Values

<a id="{SPEC.lower()}"></a>

## {SPEC}: Access

No example link in this section.

## SPEC-values-copy: Copy

[Cases](../../examples/specs/README.md#{SPEC.lower()}).
''')
        with self.assertRaisesRegex(ValueError, 'missing example backlink'):
            self.validate()

    def test_companion_is_local_source_for_an_executable(self):
        path = self.catalogue.parent/'values-and-storage/ok-0.scarp'
        path.write_text(path.read_text().replace('# Focus:', '# Companion: fixture.c\n# Focus:'))
        (path.parent/'fixture.c').write_text('int fixture(void) { return 0; }\n')
        self.validate()
        outside = path.parent.parent/'outside.c'
        outside.write_text('int fixture(void) { return 0; }\n')
        path.write_text(path.read_text().replace('fixture.c', '../outside.c'))
        with self.assertRaisesRegex(ValueError, 'Companion must be a local C source'):
            load_examples(self.root)


if __name__ == '__main__':
    unittest.main()

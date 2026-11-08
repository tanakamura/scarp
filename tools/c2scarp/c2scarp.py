"""Clang-backed C type translation; SCARP layout rules are SPEC-types-layout."""
from __future__ import annotations

import argparse
import ctypes
from dataclasses import dataclass, field
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import tomllib


class Error(Exception):
    pass


# Literals and path anchors are never names; keywords cannot name a function or a type
# (docs/language_spec/syntax-to-ast.md).
RESERVED = {'true', 'false', 'null', 'nan', 'inf', 'root', 'self', 'super'}
KEYWORDS = set('''F R U E T C V pub mod source use unit as static_if let ret if elif else while do
match case break continue defer rmb wmb mb offset ptrcast sizeof alignof zero subslice cvt const
storage fn attr export extern inline'''.split())
PRIMITIVES = {'void', 'bool', 'char', 'usize', 'isize', 'f32', 'f64'} | {
    f'{s}{n}' for s in ('i', 'u') for n in (8, 16, 32, 64)
}
# These do not change argument/return ABI or the SCARP control-flow contract.
NEUTRAL_FUNCTION_ATTRS = {
    'BuiltinAttr', 'NoThrowAttr', 'NonNullAttr', 'ReturnsNonNullAttr',
    'AllocSizeAttr', 'AllocAlignAttr', 'AllocTokenAttr', 'RestrictAttr',
    'OwnershipAttr', 'WarnUnusedResultAttr', 'DeprecatedAttr', 'UnavailableAttr',
    'PureAttr', 'ConstAttr', 'LeafAttr', 'FormatAttr', 'FormatArgAttr',
    'AccessAttr', 'VisibilityAttr', 'AsmLabelAttr', 'WeakAttr', 'NoInlineAttr',
    'AlwaysInlineAttr', 'GNUInlineAttr', 'ArtificialAttr', 'ColdAttr', 'HotAttr',
    'NoDebugAttr', 'NoSanitizeAttr', 'UsedAttr', 'UnusedAttr',
}
CONTROL_ATTRS = {'C11NoReturnAttr': 'noreturn', 'NoReturnAttr': 'noreturn',
                 'ReturnsTwiceAttr': 'returns_twice'}


def identifier(name, *, type_name=False, declared=False):
    """A SCARP name; declared names (types, functions, the module) also avoid keywords."""
    if (not isinstance(name, str) or not re.fullmatch(r'[A-Za-z_][A-Za-z0-9_]*', name)
            or name in RESERVED or (declared and name in KEYWORDS)
            or (type_name and name in PRIMITIVES)):
        raise Error(f'invalid SCARP {"type " if type_name else ""}identifier: {name!r}')
    return name


def run(command, *, cwd, source=None):
    result = subprocess.run(command, input=source, text=True, capture_output=True, cwd=cwd)
    if result.returncode:
        raise Error(f'{command[0]} failed (exit {result.returncode}):\n{result.stderr.strip()}')
    return result


def read_config(path):
    with path.open('rb') as stream:
        config = tomllib.load(stream)
    unknown = set(config) - {'module', 'headers', 'clang_args', 'structs', 'functions'}
    if unknown:
        raise Error(f'unknown configuration keys: {", ".join(sorted(unknown))}')
    identifier(config.get('module'), declared=True)
    for key in ('headers', 'clang_args'):
        value = config.get(key, [])
        if not isinstance(value, list) or not all(isinstance(x, str) for x in value):
            raise Error(f'{key} must be a list of strings')
        config[key] = value
    if not config['headers']:
        raise Error('headers must not be empty')
    for header in config['headers']:
        if not header or any(ch in header for ch in '\n\r<>"\\'):
            raise Error(f'invalid header: {header!r}; use forward slashes in paths')
    for key in ('structs', 'functions'):
        value = config.get(key, {})
        if not isinstance(value, dict):
            raise Error(f'{key} must be a table mapping SCARP names to C names')
        for name, c_name in value.items():
            identifier(name, type_name=key == 'structs', declared=True)
            if not isinstance(c_name, str) or not re.fullmatch(
                    r'(?:(?:struct|union) )?[A-Za-z_][A-Za-z0-9_]*' if key == 'structs'
                    else r'[A-Za-z_][A-Za-z0-9_]*', c_name):
                raise Error(f'invalid C name for {key}.{name}: {c_name!r}')
        config[key] = value
    if not config['structs'] and not config['functions']:
        raise Error('specify at least one struct, union or function')
    # Only parsing options are accepted, never actions, inputs, or output files.
    args = config['clang_args']
    paired = {'-I', '-isystem', '-iquote', '-idirafter', '-D', '-U', '-include',
              '-imacros', '-isysroot', '--sysroot', '-target', '--target',
              '-resource-dir'}
    single = ('-I', '-D', '-U', '-std=', '--target=', '--sysroot=',
              '-resource-dir=', '-m', '-f', '-W', '-O', '-g')
    i = 0
    while i < len(args):
        arg = args[i]
        if arg in paired:
            if i + 1 == len(args) or args[i + 1].startswith('-'):
                raise Error(f'clang_args: missing operand for {arg}')
            i += 2
        elif (arg.startswith(single) and arg not in ('-m', '-f', '-W', '-O', '-g')
              and not arg.startswith(('-fplugin', '-fmodule', '-fprofile', '-ftime-trace',
                                      '-fsyntax-only', '-frewrite', '-fdump', '-fdiagnostics'))):
            i += 1
        else:
            raise Error(f'clang_args: unsupported parsing option {arg!r}')
    return config


class Clang:
    def __init__(self, executable, cwd, args):
        try:
            from clang import cindex
        except ImportError as exc:
            raise Error('install matching Clang, libclang and Python clang bindings '
                        '(Python module clang.cindex)') from exc
        self.c = cindex
        self.cwd = cwd
        self.executable = executable
        self.version = run([executable, '--version'], cwd=cwd).stdout.splitlines()[0]
        resource = run([executable, '-print-resource-dir'], cwd=cwd).stdout.strip()
        self.args = ['-x', 'c', '-std=c11', *args, '-resource-dir=' + resource]
        # Ask the driver for the exact search path, including sysroot/multilib.
        search = run([executable, *self.args, '-E', '-v', '-'], cwd=cwd, source='').stderr
        inside = False
        includes = []
        for line in search.splitlines():
            if line == '#include <...> search starts here:':
                inside = True
            elif line == 'End of search list.':
                inside = False
            elif inside:
                includes += ['-isystem', line.strip()]
        self.lib_args = [*self.args, *includes]
        library = os.environ.get('LIBCLANG_LIBRARY_FILE')
        if library:
            cindex.Config.set_library_file(library)
        try:
            self.index = cindex.Index.create()
            self.lib = cindex.conf.lib
            self.api('clang_getClangVersion', [], cindex._CXString)
            lib_version = cindex._CXString.from_result(self.lib.clang_getClangVersion())
            driver_major = re.search(r'version (\d+)', self.version)
            library_major = re.search(r'version (\d+)', lib_version)
            if not driver_major or not library_major or driver_major[1] != library_major[1]:
                raise Error(f'Clang/libclang version mismatch: {self.version}; {lib_version}')
            self.api('clang_getFunctionTypeCallingConv', [cindex.Type], ctypes.c_uint)
            self.api('clang_getTranslationUnitTargetInfo', [cindex.TranslationUnit], ctypes.c_void_p)
            self.api('clang_TargetInfo_getTriple', [ctypes.c_void_p], cindex._CXString)
            self.api('clang_TargetInfo_getPointerWidth', [ctypes.c_void_p], ctypes.c_int)
            self.api('clang_TargetInfo_dispose', [ctypes.c_void_p], None)
        except (cindex.LibclangError, AttributeError) as exc:
            raise Error(f'cannot load compatible libclang/Python bindings: {exc}') from exc

    def api(self, name, args, result):
        function = getattr(self.lib, name)
        function.argtypes = args
        function.restype = result

    def parse(self, source):
        filename = str(self.cwd / '__c2scarp_input.c')
        try:
            tu = self.index.parse(filename, args=self.lib_args,
                                  unsaved_files=[(filename, source)])
        except self.c.TranslationUnitLoadError as exc:
            raise Error(f'libclang could not parse headers: {exc}') from exc
        errors = [str(d) for d in tu.diagnostics if d.severity >= self.c.Diagnostic.Error]
        if errors:
            raise Error('header parsing failed:\n' + '\n'.join(errors))
        for diagnostic in tu.diagnostics:
            print(diagnostic, file=sys.stderr)
        target = self.lib.clang_getTranslationUnitTargetInfo(tu)
        try:
            triple = self.c._CXString.from_result(self.lib.clang_TargetInfo_getTriple(target))
            width = self.lib.clang_TargetInfo_getPointerWidth(target)
        finally:
            self.lib.clang_TargetInfo_dispose(target)
        if not re.fullmatch(r'x86_64-.*linux.*', triple) or width != 64:
            raise Error(f'unsupported target: {triple} (pointer width {width}); '
                        'require Linux x86-64 LP64 / System V AMD64')
        self.triple = triple
        # The driver must agree with the library on the data model, not just target text.
        macros = run([self.executable, *self.args, '-dM', '-E', '-'],
                     cwd=self.cwd, source='').stdout
        values = dict(re.findall(r'^#define (\w+) (.+)$', macros, re.M))
        expected = {'__SIZEOF_POINTER__': '8', '__SIZEOF_LONG__': '8',
                    '__SIZEOF_INT__': '4', '__SIZEOF_SHORT__': '2',
                    '__SIZEOF_FLOAT__': '4', '__SIZEOF_DOUBLE__': '8',
                    '__CHAR_BIT__': '8', '__BYTE_ORDER__': '__ORDER_LITTLE_ENDIAN__'}
        if any(values.get(k) != v for k, v in expected.items()):
            raise Error('unsupported target data model; require little-endian Linux x86-64 LP64')
        tree = json.loads(run([self.executable, *self.args, '-Xclang', '-ast-dump=json',
                               '-fsyntax-only', '-'], cwd=self.cwd, source=source).stdout)
        self.functions = {}
        for node in tree.get('inner', []):
            if node.get('kind') == 'FunctionDecl':
                self.functions.setdefault(node['name'], []).append(node)
        return tu


@dataclass
class Type:
    text: str
    size: int | None
    align: int | None
    # Every bit pattern is a value: what a union field must be (SPEC-types-unions).
    plain: bool = True


@dataclass
class Record:
    name: str
    cursor: object
    complete: bool = False
    state: str = 'new'
    fields: list = field(default_factory=list)
    size: int | None = None
    align: int | None = None
    natural_align: int | None = None
    union: bool = False
    plain: bool = True


def round_up(value, alignment):
    return (value + alignment - 1) // alignment * alignment


def desugar(ty):
    while ty.kind.name in ('TYPEDEF', 'ELABORATED'):
        if ty.kind.name == 'TYPEDEF':
            ty = ty.get_declaration().underlying_typedef_type
        else:
            ty = ty.get_named_type()
    return ty


def type_attrs(ty):
    """Canonical Clang spellings contain nested function attributes as well.

    Count an attribute on this function only when it is not on a child type.
    This avoids marking a function noreturn just because it accepts/returns a
    noreturn callback. Type spellings are never used to infer C scalar widths.
    """
    def counts(t):
        names = []
        for match in re.finditer(r'__attribute__\s*\(\((.*?)\)\)', t.spelling):
            names.extend(re.findall(r'\b[A-Za-z_]\w*\b', match[1]))
        return names
    own = counts(ty)
    for child in [ty.get_result(), *ty.argument_types()]:
        for name in counts(child.get_canonical()):
            if name in own:
                own.remove(name)
    unknown = set(own) - {'noreturn', '__noreturn__'}
    if unknown:
        raise Error(f'unsupported function type attributes: {", ".join(sorted(unknown))}')
    return {'noreturn'} if own else set()


class Generator:
    def __init__(self, clang, tu, config):
        self.clang, self.c, self.tu, self.config = clang, clang.c, tu, config
        self.records = {}
        self.aliases = {}
        self.used_names = set(PRIMITIVES) | RESERVED | set(config['structs'])
        self.functions = []
        self.deferred_layouts = []
        self.types_by_name = {}
        self.funcs_by_name = {}
        for cursor in tu.cursor.get_children():
            if cursor.kind == self.c.CursorKind.STRUCT_DECL:
                self.types_by_name['struct ' + cursor.spelling] = cursor.type
            elif cursor.kind == self.c.CursorKind.UNION_DECL:
                self.types_by_name['union ' + cursor.spelling] = cursor.type
            elif cursor.kind == self.c.CursorKind.TYPEDEF_DECL:
                self.types_by_name[cursor.spelling] = cursor.type
            elif cursor.kind == self.c.CursorKind.FUNCTION_DECL:
                self.funcs_by_name.setdefault(cursor.spelling, []).append(cursor)

    def fail(self, path, message, cursor=None):
        where = ''
        if cursor is not None and cursor.location.file:
            loc = cursor.location
            where = f'{loc.file}:{loc.line}:{loc.column}: '
        raise Error(f'{where}{path}: {message}')

    def record(self, ty, path, *, complete=False, name=None):
        cursor = ty.get_declaration()
        definition = cursor.get_definition()
        if definition:
            cursor = definition
        key = cursor.get_usr()
        if not key:
            self.fail(path, 'record has no stable Clang identity', cursor)
        if key not in self.records:
            if name is None:
                base = 'anonymous_record' if cursor.is_anonymous() else cursor.spelling
                base = base or 'anonymous_record'
                base = re.sub(r'[^A-Za-z0-9_]', '_', base)
                if not base or base[0].isdigit():
                    base = 'c_' + base
                if base in RESERVED or base in PRIMITIVES or base in KEYWORDS:
                    base = 'c_' + base
                name = base
                suffix = 2
                while name in self.used_names:
                    name = f'{base}_{suffix}'
                    suffix += 1
            self.used_names.add(name)
            self.records[key] = Record(name, cursor,
                                       union=cursor.kind == self.c.CursorKind.UNION_DECL)
        rec = self.records[key]
        if name and name != rec.name:
            self.aliases[name] = rec.name
        if complete:
            rec.complete = True
        return key, rec

    def layout(self, key, path):
        rec = self.records[key]
        if rec.state == 'done':
            return
        if rec.state == 'busy':
            self.fail(path, 'recursive by-value struct layout', rec.cursor)
        rec.state = 'busy'
        cursor, ty = rec.cursor, rec.cursor.type
        what = 'union' if rec.union else 'struct'
        if not cursor.is_definition():
            self.fail(path, f'incomplete {what} required by value', cursor)
        attributes = {n.kind.name for n in cursor.get_children() if n.kind.is_attribute()}
        if attributes - {'ALIGNED_ATTR'}:
            self.fail(path, f'unsupported {what} attributes: {sorted(attributes)}', cursor)
        size, align = ty.get_size(), ty.get_align()
        if size <= 0 or align <= 0 or align & (align - 1):
            self.fail(path, f'unsupported {what} layout (size={size}, align={align})', cursor)
        offset, natural = 0, 1
        names = set()
        for index, fld in enumerate(ty.get_fields()):
            label = fld.spelling or f'<anonymous field {index}>'
            fpath = f'{path} -> field {label}'
            if fld.is_bitfield():
                self.fail(fpath, 'bitfields cannot be represented in SCARP', fld)
            if not fld.spelling or fld.is_anonymous_record_decl():
                self.fail(fpath, 'anonymous struct/union fields are unsupported', fld)
            attrs = [n.kind.name for n in fld.get_children() if n.kind.is_attribute()]
            if attrs:
                self.fail(fpath, f'unsupported field attributes: {attrs}', fld)
            field_name = fld.spelling
            if field_name in RESERVED:
                field_name = 'c_' + field_name
            while field_name in names:
                field_name = 'c_' + field_name
            try:
                identifier(field_name)
            except Error as exc:
                self.fail(fpath, str(exc), fld)
            names.add(field_name)
            translated = self.convert(fld.type, fpath, cursor=fld)
            if rec.union and not translated.plain:
                self.fail(fpath, f'a union field must be an integer, float or pointer, or made only of '
                          f'them; {translated.text} is not (SPEC-types-unions)', fld)
            rec.plain = rec.plain and translated.plain
            at = 0 if rec.union else round_up(offset, translated.align)
            actual = fld.get_field_offsetof()
            if actual != at * 8:
                self.fail(fpath, f'layout mismatch: Clang offset {actual} bits, '
                          f'SCARP offset {at * 8} bits', fld)
            rec.fields.append((field_name, translated.text, at, fld.spelling))
            offset = max(offset, translated.size) if rec.union else at + translated.size
            natural = max(natural, translated.align)
        if not rec.fields:
            self.fail(path, f'empty {what}s cannot be represented in SCARP', cursor)
        if align < natural or round_up(offset, align) != size:
            self.fail(path, f'layout mismatch: Clang size/alignment {size}/{align}, '
                      f'SCARP size/alignment {round_up(offset, max(align, natural))}/'
                      f'{max(align, natural)}', cursor)
        rec.size, rec.align, rec.natural_align = size, align, natural
        rec.state = 'done'

    def convert(self, ty, path, *, indirect=False, signature=False, cursor=None):
        c = self.c
        original = ty
        # Keep typedef sugar while descending: canonicalizing an entire pointer
        # or function discards alignment attributes on its child typedefs.
        semantic = desugar(ty)
        ty = ty.get_canonical()
        if ty.is_volatile_qualified():
            self.fail(path, 'volatile types cannot be represented in SCARP', cursor)
        kind = ty.kind.name
        const = ty.is_const_qualified()
        scalar = {
            'BOOL': ('bool', 1), 'CHAR_S': ('i8', 1), 'SCHAR': ('i8', 1),
            'CHAR_U': ('u8', 1), 'UCHAR': ('u8', 1),
            'FLOAT': ('f32', 4), 'DOUBLE': ('f64', 8),
        }
        if kind in ('SHORT', 'INT', 'LONG', 'LONGLONG', 'USHORT', 'UINT', 'ULONG', 'ULONGLONG'):
            size = ty.get_size()
            if size not in (1, 2, 4, 8):
                self.fail(path, f'unsupported integer width: {ty.spelling}', cursor)
            result = Type(('u' if kind.startswith('U') else 'i') + str(size * 8), size, size)
        elif kind in scalar:
            text, size = scalar[kind]
            result = Type(text, size, size, plain=kind != 'BOOL')
        elif kind == 'VOID':
            result = Type('void', None, None)
        elif kind == 'POINTER':
            pointee = self.convert(semantic.get_pointee(), path + ' -> pointee', indirect=True, cursor=cursor)
            result = Type('*' + pointee.text, 8, 8)
        elif kind == 'RECORD':
            if ty.get_declaration().kind not in (c.CursorKind.STRUCT_DECL, c.CursorKind.UNION_DECL):
                self.fail(path, f'unsupported record kind: {ty.spelling}', cursor)
            key, rec = self.record(ty, path, complete=not indirect)
            if not indirect and not signature:
                self.layout(key, path)
            result = Type(rec.name, rec.size, rec.align, plain=rec.plain)
            if signature and rec.size is None:
                self.deferred_layouts.append((original, key, path, cursor))
        elif kind == 'CONSTANTARRAY':
            element = self.convert(semantic.element_type, path + ' -> array element', cursor=cursor)
            count = ty.element_count
            if count <= 0 or element.size is None or count * element.size > 2**64 - 1:
                self.fail(path, 'unsupported zero-size or overflowing array', cursor)
            result = Type(f'[{count}]{element.text}', count * element.size, element.align,
                          plain=element.plain)
        elif kind == 'ENUM':
            result = self.convert(ty.get_declaration().enum_type, path + ' -> enum integer', cursor=cursor)
        elif kind == 'FUNCTIONPROTO':
            result = Type(self.function_type(semantic, path, cursor=cursor), None, None)
        else:
            self.fail(path, f'unsupported C type {ty.spelling!r} ({kind})', cursor)
        if kind not in ('VOID', 'FUNCTIONPROTO') and result.size is not None:
            self.check_type_layout(original, result, path, cursor)
        if const and kind != 'VOID':
            result = Type('const ' + result.text, result.size, result.align, plain=False)
        return result

    def check_type_layout(self, original, translated, path, cursor):
        if (translated.size, translated.align) != (original.get_size(), original.get_align()):
            self.fail(path, f'type layout mismatch for {original.spelling}: '
                      f'Clang {original.get_size()}/{original.get_align()}, '
                      f'SCARP {translated.size}/{translated.align}', cursor)

    def function_parts(self, ty, path, extra_attrs=(), cursor=None):
        if ty.kind != self.c.TypeKind.FUNCTIONPROTO:
            self.fail(path, 'function without a prototype is unsupported', cursor)
        convention = self.clang.lib.clang_getFunctionTypeCallingConv(ty)
        if convention != 1:  # CXCallingConv_C
            self.fail(path, f'unsupported calling convention {convention}', cursor)
        try:
            attrs = type_attrs(ty.get_canonical()) | set(extra_attrs)
        except Error as exc:
            self.fail(path, str(exc), cursor)
        if len(attrs) > 1:
            self.fail(path, 'noreturn and returns_twice cannot coexist in SCARP', cursor)
        params = []
        adjusted_args = list(ty.get_canonical().argument_types())
        for i, arg in enumerate(ty.argument_types()):
            arg_path = f'{path} -> parameter {i}'
            semantic = desugar(arg)
            if semantic.kind.name in ('CONSTANTARRAY', 'INCOMPLETEARRAY', 'VARIABLEARRAY',
                                       'DEPENDENTSIZEDARRAY', 'FUNCTIONPROTO', 'FUNCTIONNOPROTO'):
                # Clang preserves pre-adjustment array/function syntax in the
                # sugared signature. Decay the parameter, retaining typedef
                # layout information on its element/function target.
                adjusted = adjusted_args[i]
                if adjusted.kind != self.c.TypeKind.POINTER or adjusted.is_volatile_qualified():
                    self.fail(arg_path, 'unsupported adjusted parameter type', cursor)
                target = semantic.element_type if 'ARRAY' in semantic.kind.name else semantic
                pointee = self.convert(target, arg_path + ' -> adjusted pointee',
                                       indirect=True, cursor=cursor)
                params.append(('const ' if adjusted.is_const_qualified() else '') + '*' + pointee.text)
            else:
                params.append(self.convert(arg, arg_path, signature=True, cursor=cursor).text)
        if ty.is_function_variadic():
            params.append('...')
        result = self.convert(ty.get_result(), path + ' -> return', signature=True, cursor=cursor).text
        result = '' if result == 'void' else ' -> ' + result
        return params, result, (' attr(' + ', '.join(sorted(attrs)) + ')' if attrs else '')

    def function_type(self, ty, path, cursor=None):
        params, result, attrs = self.function_parts(ty, path, cursor=cursor)
        return f'fn({", ".join(params)}){result}{attrs}'

    def generate(self):
        # Reserve every requested name before walking dependencies, and register
        # all explicit records before any pointer can create an opaque version.
        for name, c_name in self.config['structs'].items():
            ty = self.types_by_name.get(c_name)
            if ty is None:
                self.fail(f'struct {name}', f'C declaration {c_name!r} not found')
            ty = ty.get_canonical()
            if ty.kind != self.c.TypeKind.RECORD or ty.get_declaration().kind not in (
                    self.c.CursorKind.STRUCT_DECL, self.c.CursorKind.UNION_DECL):
                self.fail(f'struct {name}', f'{c_name!r} is not a struct or union')
            self.record(ty, f'struct {name}', complete=True, name=name)
        for name, c_name in self.config['structs'].items():
            ty = self.types_by_name[c_name]
            if ty.get_canonical().is_const_qualified():
                self.fail(f'struct {name}', 'select an unqualified struct type', ty.get_declaration())
            self.convert(ty, 'struct ' + name, cursor=ty.get_declaration())
        for name, c_name in self.config['functions'].items():
            declarations = self.funcs_by_name.get(c_name)
            if not declarations:
                self.fail(f'function {name}', f'C function {c_name!r} not found (macros are not functions)')
            cursor = declarations[-1]
            path = f'function {name} ({c_name})'
            if (cursor.linkage != self.c.LinkageKind.EXTERNAL
                    or any(d.is_definition() for d in declarations)):
                self.fail(path, 'require an external declaration without an inline/static body', cursor)
            attrs = set()
            ast_nodes = self.clang.functions.get(c_name, [])
            if not ast_nodes:
                self.fail(path, 'Clang AST metadata missing', cursor)
            for node in ast_nodes:
                for child in node.get('inner', []):
                    k = child['kind']
                    if k in CONTROL_ATTRS:
                        attrs.add(CONTROL_ATTRS[k])
                    elif k.endswith('Attr') and k not in NEUTRAL_FUNCTION_ATTRS:
                        self.fail(path, f'unsupported function attribute {k}', cursor)
                    if k == 'ParmVarDecl':
                        param_attrs = [v['kind'] for v in child.get('inner', [])
                                       if v['kind'].endswith('Attr')]
                        if param_attrs:
                            self.fail(path, f'unsupported parameter attributes: {param_attrs}', cursor)
            params, result, attributes = self.function_parts(
                cursor.type, path, attrs, cursor)
            symbol = cursor.mangled_name
            if not re.fullmatch(r'[A-Za-z_][A-Za-z0-9_]*', symbol):
                self.fail(path, f'linkage name {symbol!r} is not a C identifier', cursor)
            if any(f[1] == symbol for f in self.functions):
                self.fail(path, f'duplicate linkage symbol {symbol!r}', cursor)
            names = []
            for i, argument in enumerate(cursor.get_arguments()):
                label = argument.spelling
                if (not re.fullmatch(r'[A-Za-z_][A-Za-z0-9_]*', label or '') or label in RESERVED
                        or label in names):
                    label = f'arg{i}'
                names.append(label)
            self.functions.append((name, symbol, params, result, attributes, names))
        # Callback signatures can mention their enclosing record by value.
        # This requires a definition, but is not a recursive memory layout.
        # Validate signature-only dependencies after their enclosing layouts.
        while pending := [key for key, rec in self.records.items()
                          if rec.complete and rec.state != 'done']:
            for key in pending:
                self.layout(key, 'struct ' + self.records[key].name)
        for original, key, path, cursor in self.deferred_layouts:
            rec = self.records[key]
            self.check_type_layout(original, Type(rec.name, rec.size, rec.align), path, cursor)
        lines = ['# Generated by c2scarp; do not edit.',
                 '# ' + self.clang.version, '# target: ' + self.clang.triple,
                 '# clang_args: ' + json.dumps(self.clang.args, ensure_ascii=True),
                 '# headers: ' + json.dumps(self.config['headers'], ensure_ascii=True),
                 f'unit {self.config["module"]}', '']
        for rec in sorted(self.records.values(), key=lambda r: r.name):
            if not rec.complete:
                lines += [f'pub R {rec.name}', '']
                continue
            word = 'U' if rec.union else 'R'
            lines.append(f'# {rec.name}: C {"union" if rec.union else "struct"}, '
                         f'size={rec.size}, align={rec.align}')
            for name, text, offset, c_name in rec.fields:
                lines.append(f'#   {name}: offset={offset}' + ('' if name == c_name else f', C {c_name}'))
            align = f' attr(align({rec.align}))' if rec.align > rec.natural_align else ''
            lines.append(f'pub {word} {rec.name}{align}:')
            for name, text, offset, c_name in rec.fields:
                lines.append(f'\t{name}: {text}')
            lines.append('')
        for name, target in sorted(self.aliases.items()):
            lines.append(f'pub T {name} = {target}')
        for name, symbol, params, result, attrs, names in self.functions:
            parameter_list = ', '.join(t if t == '...' else f'{names[i]}: {t}'
                                       for i, t in enumerate(params))
            lines.append(f'pub F {name}({parameter_list}){result}{attrs} extern "{symbol}"')
        return '\n'.join(lines).rstrip() + '\n'


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('config', type=Path, help='TOML export configuration')
    parser.add_argument('-o', '--output', type=Path, help='output module (default: stdout)')
    parser.add_argument('--clang', default='clang', help='matching Clang driver (default: clang)')
    args = parser.parse_args(argv)
    try:
        path = args.config.resolve()
        config = read_config(path)
        executable = str(Path(args.clang).resolve()) if '/' in args.clang else args.clang
        clang = Clang(executable, path.parent, config['clang_args'])
        # Quoted includes permit local headers relative to the configuration.
        source = ''.join(f'#include "{h}"\n' for h in config['headers'])
        # libclang resolves relative -I/-include arguments against the process cwd.
        original_cwd = Path.cwd()
        try:
            os.chdir(path.parent)
            tu = clang.parse(source)
            output = Generator(clang, tu, config).generate()
        finally:
            os.chdir(original_cwd)
        if args.output:
            destination = args.output.resolve()
            if destination == path:
                raise Error('output must not overwrite the TOML configuration')
            temporary = None
            try:
                with tempfile.NamedTemporaryFile(mode='w', encoding='utf-8',
                                                 dir=destination.parent, delete=False) as stream:
                    temporary = Path(stream.name)
                    stream.write(output)
                temporary.replace(destination)
            finally:
                if temporary is not None:
                    temporary.unlink(missing_ok=True)
        else:
            sys.stdout.write(output)
    except (Error, OSError, tomllib.TOMLDecodeError, ValueError) as exc:
        print(f'c2scarp: {exc}', file=sys.stderr)
        return 1
    return 0

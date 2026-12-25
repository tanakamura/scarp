// Direct object output: the ELF64 relocatable that
// -o writes. It is written from the same image as the assembly text, so it has no encoding of its own.
package backend

import (
	"encoding/binary"
	"scarpc/check"
	"sort"
	"strings"
)

const (
	elfTypeRel      = 1
	elfMachineX8664 = 62
	elfHeaderSize   = 64
	elfSectionSize  = 64
	elfSymbolSize   = 24
	elfRelaSize     = 24

	shtProgbits = 1
	shtSymtab   = 2
	shtStrtab   = 3
	shtRela     = 4
	shtNobits   = 8

	shfWrite     = 0x1
	shfAlloc     = 0x2
	shfExecinstr = 0x4
	shfInfoLink  = 0x40

	stbLocal   = 0
	stbGlobal  = 1
	sttNotype  = 0
	sttObject  = 1
	sttFunc    = 2
	sttSection = 3

	rX8664PC32         = 2
	rX8664PLT32        = 4
	rX8664REXGOTPCRELX = 42
)

// Section indices of .text and .rodata; the section header table starts with the null section.
// .data and .bss follow when the program defines V.
const (
	sectionText   = 1
	sectionRodata = 2
)

// elfSection is one section of the file. link and info are section indices, set once every section is placed.
type elfSection struct {
	name    string
	kind    uint32
	flags   uint64
	data    []byte
	size    int // of .bss, which has no bytes in the file
	align   uint64
	entsize uint64
	link    int
	info    uint32
}

// elfSymbol is one entry of .symtab.
type elfSymbol struct {
	name  string
	bind  byte
	kind  byte
	shndx uint16
	value uint64
	size  uint64
}

// objectReloc is one entry of .rela.text before its symbol index is known. A target that is a local
// label of .rodata, .data or .bss refers to the section symbol of its section, with the label's
// offset in its addend.
type objectReloc struct {
	offset  uint64
	kind    uint32
	target  string
	addend  int64
	section int // the section index of a local label; 0 for a symbol
}

// symbolNames lists the labels that are symbols, in order: the .globl names, the names that are
// .type @function among them, and the other labels that do not start with .L.
func symbolNames(machine []check.Instruction) (globals []string, functions map[string]bool, labels []string, names [][2]string) {
	functions = map[string]bool{}
	seen := map[string]bool{}
	var candidates []string
	for _, i := range machine {
		switch {
		case i.Opcode == VM_GLOBAL:
			if !seen[i.Left.Name] {
				seen[i.Left.Name] = true
				globals = append(globals, i.Left.Name)
			}
		case i.Opcode == VM_FUNCTION_TYPE:
			functions[i.Left.Name] = true
		case i.Opcode == VM_FUNCTION_NAME:
			names = append(names, [2]string{i.Left.Name, i.Right.Name})
		case i.Opcode == VM_LABEL && i.Left.Kind == VM_OPERAND_SYMBOL && !strings.HasPrefix(i.Left.Name, ".L"):
			candidates = append(candidates, i.Left.Name)
		}
	}
	for _, name := range candidates {
		if !seen[name] {
			seen[name] = true
			labels = append(labels, name)
		}
	}
	return globals, functions, labels, names
}

// objectFile writes the ELF64 relocatable of a placed program: .text, .rodata, .rela.text when there
// are relocations, .note.GNU-stack, .symtab, .strtab and .shstrtab.
func objectFile(img *Image, machine []check.Instruction) []byte {
	globals, functions, labels, names := symbolNames(machine)
	sectionData, sectionBss := 0, 0
	next := sectionRodata + 1
	if len(img.data.items) != 0 {
		sectionData, next = next, next+1
	}
	if len(img.bss.items) != 0 {
		sectionBss = next
	}
	// localData finds a label of .data or .bss that is not exported: its section and offset.
	localData := func(name string) (int, int, bool) {
		if strings.HasPrefix(name, ".L") {
			if at, ok := img.data.labels[name]; ok {
				return sectionData, at, true
			}
			if at, ok := img.bss.labels[name]; ok {
				return sectionBss, at, true
			}
		}
		return 0, 0, false
	}

	var relocs []objectReloc
	for _, line := range img.Lines {
		for _, r := range line.Relocs {
			kind := uint32(rX8664PC32)
			switch r.kind {
			case relocPLT32:
				kind = rX8664PLT32
			case relocGOTPCRELX:
				kind = rX8664REXGOTPCRELX
			}
			reloc := objectReloc{offset: uint64(line.Offset + r.At), kind: kind, target: r.target, addend: -int64(r.distance)}
			if at, ok := img.rodataLabels[r.target]; ok {
				reloc.section = sectionRodata
				reloc.addend += int64(at)
			} else if section, at, ok := localData(r.target); ok {
				reloc.section = section
				reloc.addend += int64(at)
			}
			relocs = append(relocs, reloc)
		}
	}
	sort.SliceStable(relocs, func(a, b int) bool { return relocs[a].offset < relocs[b].offset })

	// Symbols: the null symbol, then the locals, then the globals. The section symbols of .rodata,
	// .data and .bss are local and come first, in that order, when a relocation uses them.
	symbols := []elfSymbol{{}}
	index := map[string]int{}
	sectionSymbol := map[int]int{}
	for _, section := range []int{sectionRodata, sectionData, sectionBss} {
		for _, r := range relocs {
			if section != 0 && r.section == section {
				sectionSymbol[section] = len(symbols)
				symbols = append(symbols, elfSymbol{bind: stbLocal, kind: sttSection, shndx: uint16(section)})
				break
			}
		}
	}
	for _, name := range labels {
		if at, ok := img.labels[name]; ok {
			index[name] = len(symbols)
			symbols = append(symbols, elfSymbol{name: name, bind: stbLocal, kind: sttNotype, shndx: sectionText, value: uint64(at)})
		} else if at, ok := img.rodataLabels[name]; ok {
			index[name] = len(symbols)
			symbols = append(symbols, elfSymbol{name: name, bind: stbLocal, kind: sttNotype, shndx: sectionRodata, value: uint64(at)})
		}
	}
	// Each function is a local function symbol of its source name, up to the next one, so a debugger
	// names the function of any address.
	text := uint64(len(img.TextBytes()))
	for i, pair := range names {
		start, end := uint64(img.labels[pair[0]]), text
		if i+1 < len(names) {
			end = uint64(img.labels[names[i+1][0]])
		}
		symbols = append(symbols, elfSymbol{name: pair[1], bind: stbLocal, kind: sttFunc, shndx: sectionText, value: start, size: end - start})
	}
	var undefined []string
	for _, name := range globals {
		if at, ok := img.labels[name]; ok {
			kind := byte(sttNotype)
			if functions[name] {
				kind = sttFunc
			}
			index[name] = len(symbols)
			symbols = append(symbols, elfSymbol{name: name, bind: stbGlobal, kind: kind, shndx: sectionText, value: uint64(at)})
		} else if at, ok := img.rodataLabels[name]; ok {
			index[name] = len(symbols)
			symbols = append(symbols, elfSymbol{name: name, bind: stbGlobal, kind: sttNotype, shndx: sectionRodata, value: uint64(at)})
		} else {
			undefined = append(undefined, name)
		}
	}
	for _, section := range []struct {
		data  dataSection
		index int
	}{{img.data, sectionData}, {img.bss, sectionBss}} {
		for _, d := range section.data.items {
			if d.Global {
				name := operandText(d.Label)
				index[name] = len(symbols)
				symbols = append(symbols, elfSymbol{name: name, bind: stbGlobal, kind: sttObject, shndx: uint16(section.index),
					value: uint64(section.data.labels[name]), size: uint64(d.Size)})
			}
		}
	}
	for i := range relocs {
		if relocs[i].section == 0 {
			undefined = append(undefined, relocs[i].target)
		}
	}
	for _, name := range undefined {
		if _, ok := index[name]; !ok {
			index[name] = len(symbols)
			symbols = append(symbols, elfSymbol{name: name, bind: stbGlobal, kind: sttNotype})
		}
	}
	firstGlobal := len(symbols)
	for i, s := range symbols {
		if s.bind == stbGlobal {
			firstGlobal = i
			break
		}
	}

	strtab := []byte{0}
	nameAt := make([]uint32, len(symbols))
	for i, s := range symbols {
		if s.name != "" {
			nameAt[i] = uint32(len(strtab))
			strtab = append(strtab, s.name...)
			strtab = append(strtab, 0)
		}
	}
	var symtab []byte
	for i, s := range symbols {
		symtab = binary.LittleEndian.AppendUint32(symtab, nameAt[i])
		symtab = append(symtab, s.bind<<4|s.kind, 0)
		symtab = binary.LittleEndian.AppendUint16(symtab, s.shndx)
		symtab = binary.LittleEndian.AppendUint64(symtab, s.value)
		symtab = binary.LittleEndian.AppendUint64(symtab, s.size)
	}

	var rela []byte
	for _, r := range relocs {
		symbol := index[r.target]
		if r.section != 0 {
			symbol = sectionSymbol[r.section]
		}
		rela = binary.LittleEndian.AppendUint64(rela, r.offset)
		rela = binary.LittleEndian.AppendUint64(rela, uint64(symbol)<<32|uint64(r.kind))
		rela = binary.LittleEndian.AppendUint64(rela, uint64(r.addend))
	}

	sections := []elfSection{
		{},
		{name: ".text", kind: shtProgbits, flags: shfAlloc | shfExecinstr, data: img.TextBytes(), align: uint64(img.textAlign)},
		{name: ".rodata", kind: shtProgbits, flags: shfAlloc, data: img.rodata, align: uint64(img.rodataAlign)},
	}
	if sectionData != 0 {
		sections = append(sections, elfSection{name: ".data", kind: shtProgbits, flags: shfWrite | shfAlloc, data: img.data.bytes,
			align: uint64(img.data.align)})
	}
	if sectionBss != 0 {
		sections = append(sections, elfSection{name: ".bss", kind: shtNobits, flags: shfWrite | shfAlloc, size: img.bss.size,
			align: uint64(img.bss.align)})
	}
	if len(relocs) != 0 {
		sections = append(sections, elfSection{name: ".rela.text", kind: shtRela, flags: shfInfoLink, data: rela, align: 8, entsize: elfRelaSize})
	}
	sections = append(sections,
		elfSection{name: ".note.GNU-stack", kind: shtProgbits, align: 1},
		elfSection{name: ".symtab", kind: shtSymtab, data: symtab, align: 8, entsize: elfSymbolSize},
		elfSection{name: ".strtab", kind: shtStrtab, data: strtab, align: 1},
		elfSection{name: ".shstrtab", kind: shtStrtab, align: 1})
	at := map[string]int{}
	for i, s := range sections {
		at[s.name] = i
	}
	if len(relocs) != 0 {
		sections[at[".rela.text"]].link = at[".symtab"]
		sections[at[".rela.text"]].info = sectionText
	}
	sections[at[".symtab"]].link = at[".strtab"]
	sections[at[".symtab"]].info = uint32(firstGlobal)

	shstrtab := []byte{0}
	nameOffset := make([]uint32, len(sections))
	for i := 1; i < len(sections); i++ {
		nameOffset[i] = uint32(len(shstrtab))
		shstrtab = append(shstrtab, sections[i].name...)
		shstrtab = append(shstrtab, 0)
	}
	sections[at[".shstrtab"]].data = shstrtab

	out := make([]byte, elfHeaderSize)
	offsets := make([]uint64, len(sections))
	for i := 1; i < len(sections); i++ {
		for uint64(len(out))%sections[i].align != 0 {
			out = append(out, 0)
		}
		offsets[i] = uint64(len(out))
		out = append(out, sections[i].data...)
	}
	for len(out)%8 != 0 {
		out = append(out, 0)
	}
	shoff := len(out)
	table := make([]byte, elfSectionSize)
	for i := 1; i < len(sections); i++ {
		s := sections[i]
		table = binary.LittleEndian.AppendUint32(table, nameOffset[i])
		table = binary.LittleEndian.AppendUint32(table, s.kind)
		table = binary.LittleEndian.AppendUint64(table, s.flags)
		table = binary.LittleEndian.AppendUint64(table, 0)
		table = binary.LittleEndian.AppendUint64(table, offsets[i])
		size := len(s.data)
		if s.kind == shtNobits {
			size = s.size
		}
		table = binary.LittleEndian.AppendUint64(table, uint64(size))
		table = binary.LittleEndian.AppendUint32(table, uint32(s.link))
		table = binary.LittleEndian.AppendUint32(table, s.info)
		table = binary.LittleEndian.AppendUint64(table, s.align)
		table = binary.LittleEndian.AppendUint64(table, s.entsize)
	}
	out = append(out, table...)

	header := []byte{0x7f, 'E', 'L', 'F', 2, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	header = binary.LittleEndian.AppendUint16(header, elfTypeRel)
	header = binary.LittleEndian.AppendUint16(header, elfMachineX8664)
	header = binary.LittleEndian.AppendUint32(header, 1)
	header = binary.LittleEndian.AppendUint64(header, 0)
	header = binary.LittleEndian.AppendUint64(header, 0)
	header = binary.LittleEndian.AppendUint64(header, uint64(shoff))
	header = binary.LittleEndian.AppendUint32(header, 0)
	header = binary.LittleEndian.AppendUint16(header, elfHeaderSize)
	header = binary.LittleEndian.AppendUint16(header, 0)
	header = binary.LittleEndian.AppendUint16(header, 0)
	header = binary.LittleEndian.AppendUint16(header, elfSectionSize)
	header = binary.LittleEndian.AppendUint16(header, uint16(len(sections)))
	header = binary.LittleEndian.AppendUint16(header, uint16(at[".shstrtab"]))
	copy(out, header)
	return out
}

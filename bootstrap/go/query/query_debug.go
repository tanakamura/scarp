// Debug requests of scarpc debug (docs/user_guide/debugging.md). The request generates the
// program again with its debug view (debug.go) and answers from it: which nodes an
// address was made from and the frame there, and which instructions a node became. A binary
// is matched by its bytes, so a query about a binary that was built from other code fails.
package query

import (
	"debug/elf"
	"fmt"
	"os"
	"scarpc/backend"
	"scarpc/check"
	"scarpc/syntax"
	"sort"
	"strconv"
	"strings"
)

type queryDebug struct {
	info *backend.DebugInfo
	text []byte
	mask []bool // bytes of relocation fields, which the linker fills in
}

// debugInfo generates the program with its debug view.
func (s *Query) debugInfo(r map[string]any) (*queryDebug, error) {
	roots := s.roots
	var last error
	for _, root := range roots {
		d, err := s.debugFor(root)
		if err != nil {
			return nil, err
		}
		if len(roots) > 1 && str(r["binary"]) != "" {
			if _, err := d.textBase(str(r["binary"])); err != nil {
				last = err
				continue
			}
		}
		s.current = d
		return d, nil
	}
	return nil, last
}

func (s *Query) debugFor(root string) (*queryDebug, error) {
	if d := s.debug[root]; d != nil {
		return d, nil
	}
	a := s.analyzed()
	if len(a.diagnostics) != 0 {
		return nil, fail("CHECK_FAILED", "%d diagnostics; debug queries need a program that checks", len(a.diagnostics))
	}
	_, info, err := backend.CodegenDebug(a.programs[root])
	s.last = nil // codegen mutates the program
	if err != nil {
		return nil, err
	}
	img := &backend.Image{Lines: info.Lines}
	d := &queryDebug{info: info, text: img.TextBytes()}
	d.mask = make([]bool, len(d.text))
	for _, line := range info.Lines {
		for _, r := range line.Relocs {
			for k := 0; k < 4; k++ {
				d.mask[line.Offset+r.At+k] = true
			}
		}
	}
	if s.debug == nil {
		s.debug = map[string]*queryDebug{}
	}
	s.debug[root] = d
	return d, nil
}

// textBase finds where the program's .text lies in a binary: at 0 of .text in an object, and
// wherever its bytes are found, relocation fields aside, in a linked executable.
func (d *queryDebug) textBase(path string) (uint64, error) {
	f, err := elf.Open(path)
	if err != nil {
		return 0, fail("BAD_BINARY", "%s: %v", path, err)
	}
	defer f.Close()
	text := f.Section(".text")
	if text == nil {
		return 0, fail("BAD_BINARY", "%s has no .text", path)
	}
	data, err := text.Data()
	if err != nil {
		return 0, fail("BAD_BINARY", "%s: %v", path, err)
	}
	for at := 0; at+len(d.text) <= len(data); at++ {
		if d.matches(data[at:]) {
			return text.Addr + uint64(at), nil
		}
	}
	return 0, fail("BINARY_MISMATCH", "%s was not built from these files as they are now; build it again", path)
}

// binaryBase is the address of the program's .text in the binary of request r as the running
// process sees it: its link address moved by the load bias from "core" or "pid", if given.
func (d *queryDebug) binaryBase(r map[string]any) (uint64, error) {
	base, err := d.textBase(str(r["binary"]))
	if err != nil {
		return 0, err
	}
	bias, err := loadBias(r)
	return base + bias, err
}

// loadBias is how far a process loaded the binary from its link address (non-zero for PIE):
// the entry point of its auxiliary vector less the binary's.
func loadBias(r map[string]any) (uint64, error) {
	var auxv []byte
	switch {
	case str(r["core"]) != "":
		core, err := openCore(str(r["core"]))
		if err != nil {
			return 0, err
		}
		core.file.Close()
		auxv = core.auxv
	case r["pid"] != nil:
		pid := number(r["pid"], 0)
		exe, err1 := os.Stat(fmt.Sprintf("/proc/%d/exe", pid))
		binary, err2 := os.Stat(str(r["binary"]))
		if err1 != nil || err2 != nil || !os.SameFile(exe, binary) {
			return 0, fail("BINARY_MISMATCH", "process %d does not run %s", pid, str(r["binary"]))
		}
		var err error
		if auxv, err = os.ReadFile(fmt.Sprintf("/proc/%d/auxv", pid)); err != nil {
			return 0, fail("BAD_PROCESS", "process %d: %v", pid, err)
		}
	default:
		return 0, nil // link addresses, as objdump shows them
	}
	f, err := elf.Open(str(r["binary"]))
	if err != nil {
		return 0, fail("BAD_BINARY", "%s: %v", str(r["binary"]), err)
	}
	defer f.Close()
	for at := 0; at+16 <= len(auxv); at += 16 {
		if f.ByteOrder.Uint64(auxv[at:]) == 9 { // AT_ENTRY
			return f.ByteOrder.Uint64(auxv[at+8:]) - f.Entry, nil
		}
	}
	return 0, fail("BAD_CORE", "no entry point in the process's auxiliary vector")
}

func (d *queryDebug) matches(data []byte) bool {
	// Most positions fail on the first byte.
	if len(d.text) > 0 && !d.mask[0] && data[0] != d.text[0] {
		return false
	}
	for k, b := range d.text {
		if !d.mask[k] && data[k] != b {
			return false
		}
	}
	return true
}

// textOffset resolves the code position of a request: "binary" and "address", "function" and
// "offset", or "text_offset" of the program's .text.
func (s *Query) textOffset(d *queryDebug, r map[string]any) (int, uint64, error) {
	if str(r["function"]) != "" {
		for _, df := range d.info.Functions {
			if df.Function.Name == str(r["function"]) {
				start := d.info.Lines[d.firstInstruction(df)].Offset
				return start + number(r["offset"], 0), 0, nil
			}
		}
		return 0, 0, fail("UNKNOWN_SYMBOL", "no function %s with code", str(r["function"]))
	}
	if r["text_offset"] != nil {
		return number(r["text_offset"], -1), 0, nil
	}
	if str(r["binary"]) == "" || r["address"] == nil {
		return 0, 0, fail("BAD_REQUEST", "give binary and address, function and offset, or text_offset")
	}
	address, err := strconv.ParseUint(strings.TrimPrefix(str(r["address"]), "0x"), 16, 64)
	if err != nil {
		return 0, 0, fail("BAD_REQUEST", "address %q is not hexadecimal", str(r["address"]))
	}
	base, err := d.binaryBase(r)
	if err != nil {
		return 0, 0, err
	}
	if address < base || address >= base+uint64(len(d.text)) {
		return 0, base, fail("NO_CODE", "address 0x%x is outside the program's code (0x%x..0x%x)", address, base, base+uint64(len(d.text)))
	}
	return int(address - base), base, nil
}

func (d *queryDebug) firstInstruction(df *backend.DebugFunction) int {
	for index := df.First; index < df.End; index++ {
		if d.info.Lines[index].Encoded != nil {
			return index
		}
	}
	return df.First
}

// origin describes one origin of an instruction for a reply.
func (s *Query) origin(o check.Origin) map[string]any {
	out := map[string]any{"role": backend.OriginRoles[o.Role]}
	if o.Context != 0 {
		out["context"] = o.Context
	}
	if o.Node == nil {
		return out
	}
	if node := s.ownerOf(o.Node.Token); node != nil {
		out["at"] = s.where(node)
		out["kind"] = kindName(node)
		out["text"] = clip(s.code(node), 100)
	}
	return out
}

// locate answers which nodes the instruction at a code position was made from, and the frame there.
func (s *Query) locate(r map[string]any) (map[string]any, error) {
	d, err := s.debugInfo(r)
	if err != nil {
		return nil, err
	}
	offset, base, err := s.textOffset(d, r)
	if err != nil {
		return nil, err
	}
	index := d.info.InstructionAt(offset)
	if index < 0 {
		return nil, fail("NO_CODE", "no instruction at .text offset %d", offset)
	}
	i := d.info.Program.Machine[index]
	line := d.info.Lines[index]
	out := map[string]any{"text_offset": line.Offset, "instruction": d.info.Spelling(index)}
	if base != 0 {
		out["address"] = fmt.Sprintf("0x%x", base+uint64(line.Offset))
	}
	var origins []map[string]any
	for _, o := range i.Origins {
		origins = append(origins, s.origin(o))
	}
	out["origins"] = origins
	df := d.info.FunctionAt(index)
	if df == nil {
		return out, nil
	}
	start := d.info.Lines[d.firstInstruction(df)].Offset
	out["function"] = df.Function.Name
	out["function_offset"] = line.Offset - start
	rule := df.Frames[index]
	frame := map[string]any{"cfa": backend.FrameRuleText(rule), "return_address": "[CFA-8]", "caller_rsp": "CFA"}
	if rule.SavedRBP {
		frame["caller_rbp"] = "[CFA-16]"
	} else {
		frame["caller_rbp"] = "rbp"
	}
	f := d.logical(stackFrame{index: index, function: df, rule: rule}, false)[0]
	if locals := s.frameLocals(f, 0); locals != nil {
		frame["locals"] = locals
	}
	out["frame"] = frame
	return out, nil
}

// atNode is the node the frame is at: the expanded call, in a frame outside the innermost
// expansion, or the node the instruction i was made from.
func (f stackFrame) atNode(i check.Instruction) *check.Node {
	if f.at != nil {
		return f.at
	}
	if len(i.Origins) > 0 {
		return i.Origins[0].Node
	}
	return nil
}

// frameLocals lists the locals of the frame f (of its inline expansion) once its body frame is
// set up, with their addresses when rbp is known (not 0).
func (s *Query) frameLocals(f stackFrame, rbp uint64) []map[string]any {
	i := s.current.info.Program.Machine[f.index]
	if f.rule != backend.BodyFrame || len(i.Origins) > 0 && i.Origins[0].Role == backend.ORIGIN_PROLOGUE {
		return nil
	}
	var at any
	if node := f.atNode(i); node != nil {
		at = s.ownerOf(node.Token)
	}
	locals := []map[string]any{}
	for _, local := range f.function.Function.Locals {
		if local.Context != f.context {
			continue
		}
		decl := s.ownerOf(local.Token)
		entry := map[string]any{"name": local.Name, "type": strings.TrimRight(check.VdTypeName(local.Typ), "\x00"),
			"location": fmt.Sprintf("[rbp-%d]", local.Slot), "size": check.Unqualified(local.Typ).Size}
		if rbp != 0 {
			entry["address"] = fmt.Sprintf("0x%x", rbp-uint64(local.Slot))
		}
		if decl != nil {
			entry["at"] = s.where(decl)
		}
		entry["in_scope"] = s.inScope(decl, at)
		locals = append(locals, entry)
	}
	return locals
}

// inScope reports whether the local declared by decl is visible at node at: parameters always,
// a let or storage once a later statement of its block, or something inside one, runs.
func (s *Query) inScope(decl, at any) bool {
	if _, ok := decl.(*syntax.AstParam); ok {
		return true
	}
	l, ok := s.parents[decl]
	if !ok || at == nil {
		return false
	}
	for n := at; n != nil; {
		p, ok := s.parents[n]
		if !ok {
			return false
		}
		if p.parent == l.parent && p.field == l.field {
			return p.index > l.index
		}
		n = p.parent
	}
	return false
}

// instructions lists the instructions made from a node and the nodes inside it, or the fates of
// those nodes when there are none.
func (s *Query) instructions(r map[string]any) (map[string]any, error) {
	target, err := s.subject(r)
	if err != nil {
		return nil, err
	}
	d, err := s.debugInfo(r)
	if err != nil {
		return nil, err
	}
	var base uint64
	if str(r["binary"]) != "" {
		if base, err = d.binaryBase(r); err != nil {
			return nil, err
		}
	}
	inside := func(n any) bool {
		for ; n != nil; n = s.parents[n].parent {
			if n == target {
				return true
			}
			if _, ok := s.parents[n]; !ok {
				return false
			}
		}
		return false
	}
	function, _ := target.(*syntax.Func)
	limit := number(r["limit"], 200)
	list := []map[string]any{}
	total := 0
	for index, i := range d.info.Program.Machine {
		line := d.info.Lines[index]
		if line.Encoded == nil {
			continue
		}
		for _, o := range i.Origins {
			// A function's prologue and epilogue belong to no node inside it but to the function.
			ownFrame := o.Node == nil && o.Function != nil && function != nil && o.Function.Token == function.Name
			if !ownFrame && (o.Node == nil || !inside(s.ownerOf(o.Node.Token))) {
				continue
			}
			total++
			if len(list) < limit {
				entry := map[string]any{"text_offset": line.Offset, "instruction": d.info.Spelling(index)}
				for k, v := range s.origin(o) {
					if k != "text" {
						entry[k] = v
					}
				}
				if df := d.info.FunctionAt(index); df != nil {
					entry["function"] = df.Function.Name
					entry["function_offset"] = line.Offset - d.info.Lines[d.firstInstruction(df)].Offset
				}
				if base != 0 {
					entry["address"] = fmt.Sprintf("0x%x", base+uint64(line.Offset))
				}
				list = append(list, entry)
			}
			break
		}
	}
	out := map[string]any{"at": s.where(target), "instructions": list}
	if total > len(list) {
		out["total"] = total
	}
	if total == 0 {
		fates := map[string]bool{}
		for n, fate := range d.info.Fates {
			if inside(s.ownerOf(n.Token)) {
				fates[fate] = true
			}
		}
		reasons := []string{}
		for fate := range fates {
			reasons = append(reasons, fate)
		}
		sort.Strings(reasons)
		out["fates"] = reasons
	}
	return out, nil
}

func clip(text string, width int) string {
	if width > 0 && len(text) > width {
		return text[:width] + "…"
	}
	return text
}

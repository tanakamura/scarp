// Debug queries over core files (docs/user_guide/debugging.md): the frames of a crashed or
// gcore'd process, and the results of the expressions a frame has evaluated so far.
package query

import (
	"debug/elf"
	"fmt"
	"math"
	"scarpc/backend"
	"scarpc/check"
	"scarpc/syntax"
	"sort"
	"strconv"
	"strings"
)

// stackFrame is one frame of a core: the instruction it is at (the call, in a caller), the rule
// there, and its rbp and CFA.
type stackFrame struct {
	index    int
	function *backend.DebugFunction
	rule     check.FrameRule
	rbp, cfa uint64
	// A machine frame at an instruction of an inline expansion is a frame per expansion,
	// innermost first: context is the expansion (0: the function's own body), at the expanded
	// call a frame outside the innermost one is at, and outer that the frame is a caller's,
	// whose registers its callee overwrote.
	context int
	at      *check.Node
	outer   bool
}

// logical splits the frame f into its frames per inline expansion.
func (d *queryDebug) logical(f stackFrame, outer bool) []stackFrame {
	f.outer = outer
	if origins := d.info.Program.Machine[f.index].Origins; len(origins) > 0 {
		f.context = origins[0].Context
	}
	frames := []stackFrame{f}
	for c := f.context; c != 0; {
		call := d.info.Program.Expansions[c-1]
		g := f
		g.context, g.at = call.Context, call
		frames = append(frames, g)
		c = call.Context
	}
	return frames
}

// stack is a core's frames, walked from the registers of its first thread: each frame's rule
// gives the CFA, the return address at CFA-8 and the caller's rbp, and the call before the
// return address is the next frame's instruction. end tells why the walk stopped.
type stack struct {
	frames []stackFrame
	end    map[string]any
}

func (d *queryDebug) walk(core *coreFile, base uint64, limit int) stack {
	var out stack
	pc, rbp := core.rip, core.registers[backend.VM_REG_RBP]
	registers := map[int]uint64{backend.VM_REG_RSP: core.registers[backend.VM_REG_RSP], backend.VM_REG_RBP: rbp, backend.VM_REG_R11: core.registers[backend.VM_REG_R11]}
	for depth := 0; ; depth++ {
		at := pc
		if depth > 0 {
			at-- // a return address follows its call
		}
		index := -1
		if base <= at && at < base+uint64(len(d.text)) {
			index = d.info.InstructionAt(int(at - base))
		}
		var df *backend.DebugFunction
		if index >= 0 {
			df = d.info.FunctionAt(index)
		}
		if df == nil {
			out.end = map[string]any{"outside": fmt.Sprintf("0x%x", pc)} // the caller of the program's code, or code it calls
			return out
		}
		if len(out.frames) == limit {
			out.end = map[string]any{"truncated": true}
			return out
		}
		rule := df.Frames[index]
		cfa, ok := registers[rule.Base]
		if ok && rule.Indirect {
			cfa, ok = core.read8(cfa + uint64(rule.Deref))
		}
		if !ok {
			out.frames = append(out.frames, d.logical(stackFrame{index: index, function: df, rule: rule, rbp: rbp}, depth > 0)...)
			out.end = map[string]any{"stopped": fmt.Sprintf("the CFA %s is not readable", backend.FrameRuleText(rule))}
			return out
		}
		cfa += uint64(rule.Offset)
		out.frames = append(out.frames, d.logical(stackFrame{index: index, function: df, rule: rule, rbp: rbp, cfa: cfa}, depth > 0)...)
		if rule.SavedRBP {
			if rbp, ok = core.read8(cfa - 16); !ok {
				out.end = map[string]any{"stopped": fmt.Sprintf("the caller's rbp at 0x%x is not readable", cfa-16)}
				return out
			}
		}
		if pc, ok = core.read8(cfa - 8); !ok {
			out.end = map[string]any{"stopped": fmt.Sprintf("the return address at 0x%x is not readable", cfa-8)}
			return out
		}
		registers = map[int]uint64{backend.VM_REG_RSP: cfa, backend.VM_REG_RBP: rbp} // r11 is not kept across calls
	}
}

// coreStack opens the core of a request and walks its frames.
func (s *Query) coreStack(r map[string]any, limit int) (*queryDebug, *coreFile, uint64, stack, error) {
	if str(r["binary"]) == "" || str(r["core"]) == "" {
		return nil, nil, 0, stack{}, fail("BAD_REQUEST", "give binary and core")
	}
	d, err := s.debugInfo(r)
	if err != nil {
		return nil, nil, 0, stack{}, err
	}
	base, err := d.binaryBase(r)
	if err != nil {
		return nil, nil, 0, stack{}, err
	}
	core, err := openCore(str(r["core"]))
	if err != nil {
		return nil, nil, 0, stack{}, err
	}
	return d, core, base, d.walk(core, base, limit), nil
}

// frameEntry describes a frame for a reply: its instruction and the nodes it was made from.
func (s *Query) frameEntry(d *queryDebug, base uint64, f stackFrame) map[string]any {
	line := d.info.Lines[f.index]
	entry := map[string]any{"address": fmt.Sprintf("0x%x", base+uint64(line.Offset)), "text_offset": line.Offset,
		"instruction": d.info.Spelling(f.index), "function": f.function.Function.Name,
		"function_offset": line.Offset - d.info.Lines[d.firstInstruction(f.function)].Offset}
	if f.context != 0 {
		entry["inlined"] = d.info.Program.Expansions[f.context-1].Function.Name
	}
	var origins []map[string]any
	if f.at != nil {
		origins = append(origins, s.origin(check.Origin{Node: f.at, Role: backend.ORIGIN_CODE, Context: f.context}))
	} else {
		for _, o := range d.info.Program.Machine[f.index].Origins {
			origins = append(origins, s.origin(o))
		}
	}
	entry["origins"] = origins
	return entry
}

// backtrace lists the frames of a core file of the binary.
func (s *Query) backtrace(r map[string]any) (map[string]any, error) {
	d, core, base, st, err := s.coreStack(r, number(r["limit"], 64))
	if err != nil {
		return nil, err
	}
	defer core.file.Close()
	frames := []map[string]any{}
	for _, f := range st.frames {
		entry := s.frameEntry(d, base, f)
		if f.cfa != 0 {
			entry["cfa"] = fmt.Sprintf("0x%x", f.cfa)
		}
		if locals := s.frameLocals(f, f.rbp); locals != nil {
			entry["locals"] = locals
		}
		frames = append(frames, entry)
	}
	out := map[string]any{"frames": frames}
	for k, v := range st.end {
		out[k] = v
	}
	return out, nil
}

// values reads the results of the expressions evaluated so far in a frame of a core file: by
// default those of the statement the frame is at (or the node, outside statements), or those
// inside the subject. The value flow
// (debug.go) tells which register or frame slot still holds each result; a caller's registers
// were overwritten by its callee, so only its frame slots count.
func (s *Query) values(r map[string]any) (map[string]any, error) {
	which := number(r["frame"], 0)
	d, core, base, st, err := s.coreStack(r, which+1)
	if err != nil {
		return nil, err
	}
	defer core.file.Close()
	if which >= len(st.frames) || st.frames[which].cfa == 0 {
		return nil, fail("NO_FRAME", "the core has %d frames of the program", len(st.frames))
	}
	f := st.frames[which]
	at := d.info.Program.Machine[f.index]
	if f.rule != backend.BodyFrame || len(at.Origins) > 0 && at.Origins[0].Role == backend.ORIGIN_PROLOGUE {
		return nil, fail("NO_VALUES", "the frame is in its prologue")
	}
	var scope any
	if r["subject"] != nil {
		if scope, err = s.subject(r); err != nil {
			return nil, err
		}
	} else if node := f.atNode(at); node != nil {
		owner := s.ownerOf(node.Token)
		if scope = s.statementOf(owner); scope == nil {
			scope = owner // a block's own code, outside its statements
		}
	}
	if scope == nil {
		return nil, fail("NO_VALUES", "the frame's instruction belongs to no statement; give a subject")
	}
	held := backend.NewValueFlow(f.function, d.info.Program.Machine).Before(f.index)
	type found struct {
		node     *check.Node
		order    int
		location backend.Location
	}
	order := map[*check.Node]int{}
	for k, n := range f.function.Function.CheckedNodes {
		order[n] = k
	}
	var list []found
	for l, nodes := range held {
		if f.outer && !l.Memory {
			continue
		}
		for n := range nodes {
			if owner := s.ownerOf(n.Token); owner != nil && n.Context == f.context && s.inside(owner, scope) {
				list = append(list, found{n, order[n], l})
			}
		}
	}
	// In source order; a node once, from a register before a slot.
	sort.Slice(list, func(a, b int) bool {
		x, y := list[a], list[b]
		if x.node.Token.Offset != y.node.Token.Offset {
			return x.node.Token.Offset < y.node.Token.Offset
		}
		if x.order != y.order {
			return x.order < y.order
		}
		if x.location.Memory != y.location.Memory {
			return !x.location.Memory
		}
		return x.location.Register < y.location.Register || x.location.Offset > y.location.Offset
	})
	values := []map[string]any{}
	seen := map[*check.Node]bool{}
	for _, v := range list {
		if seen[v.node] {
			continue
		}
		seen[v.node] = true
		entry := s.origin(check.Origin{Node: v.node})
		delete(entry, "role")
		entry["type"] = strings.TrimRight(check.VdTypeName(v.node.Type), "\x00")
		entry["location"] = v.location.String()
		if raw, ok := core.location(v.location, f.rbp, backend.ValueSize(v.node)); ok {
			for k, x := range formatValue(v.node.Type, raw) {
				entry[k] = x
			}
		} else {
			entry["unreadable"] = true
		}
		values = append(values, entry)
	}
	out := s.frameEntry(d, base, f)
	out["frame"] = which
	out["scope"] = s.where(scope)
	out["values"] = values
	return out, nil
}

// statementOf is the statement of a block that holds node.
func (s *Query) statementOf(node any) any {
	for n := node; n != nil; {
		l, ok := s.parents[n]
		if !ok {
			return nil
		}
		if _, ok := l.parent.(*syntax.AstBlock); ok {
			return n
		}
		n = l.parent
	}
	return nil
}

func (s *Query) inside(node, scope any) bool {
	for n := node; n != nil; {
		if n == scope {
			return true
		}
		l, ok := s.parents[n]
		if !ok {
			return false
		}
		n = l.parent
	}
	return false
}

// formatValue reads the bytes of a result by its type: a scalar's value, or the address of the
// object holding an aggregate, a storage or a view's target.
func formatValue(qualified *check.Type, raw []byte) map[string]any {
	ty := check.Unqualified(qualified)
	var bits uint64
	for k := len(raw) - 1; k >= 0; k-- {
		bits = bits<<8 | uint64(raw[k])
	}
	switch {
	case check.Vaggregate(ty) || ty.Kind == check.TYPE_STORAGE || ty.Kind == check.TYPE_VIEW || ty.Size > 8:
		return map[string]any{"address": fmt.Sprintf("0x%x", bits)}
	}
	out := map[string]any{"bits": fmt.Sprintf("0x%x", bits)}
	switch {
	case ty.Kind == check.TYPE_BOOL:
		out["value"] = fmt.Sprint(bits&0xff != 0)
	case ty.Kind >= check.TYPE_I8 && ty.Kind <= check.TYPE_U64 && ty.Kind%2 == 0:
		shift := 64 - 8*uint(len(raw))
		out["value"] = strconv.FormatInt(int64(bits<<shift)>>shift, 10)
	case ty.Kind >= check.TYPE_I8 && ty.Kind <= check.TYPE_U64:
		out["value"] = strconv.FormatUint(bits, 10)
	case ty.Kind == check.TYPE_F64:
		out["value"] = strconv.FormatFloat(math.Float64frombits(bits), 'g', -1, 64)
	case ty.Kind == check.TYPE_F32:
		out["value"] = strconv.FormatFloat(float64(math.Float32frombits(uint32(bits))), 'g', -1, 32)
	default:
		out["value"] = fmt.Sprintf("0x%x", bits)
	}
	return out
}

// coreFile is a core dump: the registers of its first thread, its auxiliary vector and its memory.
type coreFile struct {
	file      *elf.File
	rip       uint64
	registers [16]uint64   // by VM_REG number
	xmm       [16][16]byte // xmm0-15
	auxv      []byte
}

// userRegs is where each VM_REG is in user_regs_struct (r15 r14 r13 r12 rbp rbx r11 r10 r9 r8
// rax rcx rdx rsi rdi orig_rax rip cs eflags rsp).
var userRegs = [16]int{10, 11, 12, 5, 19, 4, 13, 14, 9, 8, 7, 6, 3, 2, 1, 0}

func openCore(path string) (*coreFile, error) {
	f, err := elf.Open(path)
	if err != nil {
		return nil, fail("BAD_CORE", "%s: %v", path, err)
	}
	if f.Type != elf.ET_CORE || f.Machine != elf.EM_X86_64 {
		f.Close()
		return nil, fail("BAD_CORE", "%s is not an x86-64 core file", path)
	}
	c := &coreFile{file: f}
	registers, vectors := false, false
	for _, prog := range f.Progs {
		if prog.Type != elf.PT_NOTE {
			continue
		}
		notes := make([]byte, prog.Filesz)
		if _, err := prog.ReadAt(notes, 0); err != nil {
			continue
		}
		for len(notes) >= 12 {
			name := (int(f.ByteOrder.Uint32(notes)) + 3) &^ 3
			size := int(f.ByteOrder.Uint32(notes[4:]))
			kind := f.ByteOrder.Uint32(notes[8:])
			desc := notes[12+name:]
			if len(desc) < size {
				break
			}
			switch {
			case kind == check.TYPE_BOOL && size >= 112+27*8 && !registers: // NT_PRSTATUS of the first thread; user_regs_struct at 112
				for reg, at := range userRegs {
					c.registers[reg] = f.ByteOrder.Uint64(desc[112+8*at:])
				}
				c.rip = f.ByteOrder.Uint64(desc[112+8*16:])
				registers = true
			case kind == check.TYPE_I8 && size >= 512 && !vectors: // NT_PRFPREG (fxsave) of the first thread; xmm0 at 160
				for x := range c.xmm {
					copy(c.xmm[x][:], desc[160+16*x:])
				}
				vectors = true
			case kind == check.TYPE_I32: // NT_AUXV
				c.auxv = desc[:size]
			}
			notes = desc[(size+3)&^3:]
		}
	}
	if !registers {
		f.Close()
		return nil, fail("BAD_CORE", "%s has no thread registers", path)
	}
	return c, nil
}

// location reads size bytes of l in the frame whose rbp is given.
func (c *coreFile) location(l backend.Location, rbp uint64, size int) ([]byte, bool) {
	switch {
	case l.Memory:
		return c.read(rbp+uint64(l.Offset), size)
	case l.Register >= 16:
		return append([]byte(nil), c.xmm[l.Register-16][:size]...), true
	}
	var b [8]byte
	c.file.ByteOrder.PutUint64(b[:], c.registers[l.Register])
	return b[:size], true
}

func (c *coreFile) read8(address uint64) (uint64, bool) {
	b, ok := c.read(address, 8)
	if !ok {
		return 0, false
	}
	return c.file.ByteOrder.Uint64(b), true
}

func (c *coreFile) read(address uint64, size int) ([]byte, bool) {
	for _, prog := range c.file.Progs {
		if prog.Type == elf.PT_LOAD && prog.Vaddr <= address && address+uint64(size) <= prog.Vaddr+prog.Filesz {
			b := make([]byte, size)
			if _, err := prog.ReadAt(b, int64(address-prog.Vaddr)); err != nil {
				return nil, false
			}
			return b, true
		}
	}
	return nil, false
}

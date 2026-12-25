// scarp-run runs a program and, when a signal kills it, writes a core file of it and asks
// `scarpc debug` where it stopped (docs/user_guide/debugging.md). It knows nothing of SCARP: it
// controls the process, and scarpc debug maps the core to the program's code, frames and values.
//
//	scarp-run --entry path [--core file] [--frames n] program [args...]
//
// The program's stdin, stdout, stderr and exit status pass through; a program killed by signal
// s exits 128+s, as in a shell. The report goes to stderr after the program's own output.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

func main() {
	entry := flag.String("entry", "", "the program's entry file or directory, as scarpc was given it")
	corePath := flag.String("core", "", "where to write the core file (default: a file in the temporary directory)")
	frames := flag.Int("frames", 16, "frames to report")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: scarp-run --entry path [--core file] [--frames n] program [args...]")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}
	program, err := exec.LookPath(flag.Arg(0))
	if err == nil {
		program, err = filepath.Abs(program)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "scarp-run: %v\n", err)
		os.Exit(127)
	}
	status, signal, core, err := run(program, flag.Args(), *corePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "scarp-run: %v\n", err)
		os.Exit(125)
	}
	if signal == 0 {
		os.Exit(status)
	}
	fmt.Fprintf(os.Stderr, "scarp-run: %s killed by %s; core in %s\n", flag.Arg(0), signalName(signal), core)
	report(program, core, *entry, *frames)
	os.Exit(128 + int(signal))
}

// fatal signals are those that end the program with a core by default.
var fatal = map[syscall.Signal]bool{syscall.SIGILL: true, syscall.SIGSEGV: true, syscall.SIGFPE: true,
	syscall.SIGBUS: true, syscall.SIGABRT: true, syscall.SIGSYS: true, syscall.SIGTRAP: true}

// run runs the program traced; on a fatal signal it writes a core and lets the signal kill it.
func run(program string, args []string, corePath string) (int, syscall.Signal, string, error) {
	runtime.LockOSThread() // ptrace requests come from the thread that traces
	cmd := exec.Command(program, args[1:]...)
	cmd.Args[0] = args[0]
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Ptrace: true}
	if err := cmd.Start(); err != nil {
		return 0, 0, "", err
	}
	pid := cmd.Process.Pid
	var ws syscall.WaitStatus
	if _, err := syscall.Wait4(pid, &ws, 0, nil); err != nil { // stopped at its exec
		return 0, 0, "", err
	}
	deliver := 0
	for {
		if err := syscall.PtraceCont(pid, deliver); err != nil {
			return 0, 0, "", err
		}
		if _, err := syscall.Wait4(pid, &ws, 0, nil); err != nil {
			return 0, 0, "", err
		}
		switch {
		case ws.Exited():
			return ws.ExitStatus(), 0, "", nil
		case ws.Signaled():
			return 0, ws.Signal(), "", nil
		case ws.Stopped():
			signal := ws.StopSignal()
			deliver = int(signal)
			if fatal[signal] {
				path, err := writeCore(pid, signal, corePath)
				if err != nil {
					fmt.Fprintf(os.Stderr, "scarp-run: no core: %v\n", err)
					path = ""
				}
				// Kill it rather than deliver the signal, whose default action would dump a core of its own.
				syscall.Kill(pid, syscall.SIGKILL)
				syscall.PtraceCont(pid, 0)
				syscall.Wait4(pid, &ws, 0, nil)
				return 0, signal, path, nil
			}
		}
	}
}

// writeCore writes an ELF core file of the stopped process: its registers, auxiliary vector and
// writable memory (the stack, the heap and the data the program changed).
func writeCore(pid int, signal syscall.Signal, path string) (string, error) {
	var regs syscall.PtraceRegs
	if err := syscall.PtraceGetRegs(pid, &regs); err != nil {
		return "", err
	}
	var fpregs [512]byte
	if _, _, errno := syscall.Syscall6(syscall.SYS_PTRACE, 14 /* PTRACE_GETFPREGS */, uintptr(pid), 0,
		uintptr(unsafe.Pointer(&fpregs[0])), 0, 0); errno != 0 {
		return "", errno
	}
	auxv, err := os.ReadFile(fmt.Sprintf("/proc/%d/auxv", pid))
	if err != nil {
		return "", err
	}
	type segment struct {
		start uint64
		data  []byte
		flags uint32
	}
	var segments []segment
	maps, err := os.ReadFile(fmt.Sprintf("/proc/%d/maps", pid))
	if err != nil {
		return "", err
	}
	mem, err := os.Open(fmt.Sprintf("/proc/%d/mem", pid))
	if err != nil {
		return "", err
	}
	defer mem.Close()
	for _, line := range strings.Split(string(maps), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[1][1] != 'w' {
			continue
		}
		bounds := strings.SplitN(fields[0], "-", 2)
		start, _ := strconv.ParseUint(bounds[0], 16, 64)
		end, _ := strconv.ParseUint(bounds[1], 16, 64)
		data := make([]byte, end-start)
		if _, err := mem.ReadAt(data, int64(start)); err != nil {
			continue
		}
		flags := uint32(2 | 4) // PF_W | PF_R
		if fields[1][2] == 'x' {
			flags |= 1
		}
		segments = append(segments, segment{start, data, flags})
	}

	le := binary.LittleEndian
	var notes bytes.Buffer
	note := func(kind uint32, desc []byte) {
		binary.Write(&notes, le, [3]uint32{5, uint32(len(desc)), kind})
		notes.WriteString("CORE\x00\x00\x00\x00")
		notes.Write(desc)
		notes.Write(make([]byte, (4-len(desc)%4)%4))
	}
	prstatus := make([]byte, 336)
	le.PutUint32(prstatus[0:], uint32(signal))  // pr_info.si_signo
	le.PutUint16(prstatus[12:], uint16(signal)) // pr_cursig
	le.PutUint32(prstatus[32:], uint32(pid))    // pr_pid
	var registers bytes.Buffer
	binary.Write(&registers, le, regs) // user_regs_struct
	copy(prstatus[112:], registers.Bytes())
	note(1, prstatus) // NT_PRSTATUS
	note(2, fpregs[:])
	note(6, auxv)

	const header, entry = 64, 56
	count := 1 + len(segments)
	offset := uint64(header + entry*count)
	var out bytes.Buffer
	ident := [16]byte{0x7f, 'E', 'L', 'F', 2, 1, 1}
	out.Write(ident[:])
	binary.Write(&out, le, struct {
		Type, Machine              uint16
		Version                    uint32
		Entry, Phoff, Shoff        uint64
		Flags                      uint32
		Ehsize, Phentsize, Phnum   uint16
		Shentsize, Shnum, Shstrndx uint16
	}{4, 62, 1, 0, header, 0, 0, header, entry, uint16(count), 0, 0, 0})
	program := func(kind, flags uint32, offset, vaddr, size uint64, align uint64) {
		binary.Write(&out, le, struct {
			Type, Flags          uint32
			Offset, Vaddr, Paddr uint64
			Filesz, Memsz, Align uint64
		}{kind, flags, offset, vaddr, 0, size, size, align})
	}
	program(4, 0, offset, 0, uint64(notes.Len()), 4) // PT_NOTE
	offset += uint64(notes.Len())
	for _, s := range segments {
		program(1, s.flags, offset, s.start, uint64(len(s.data)), 1) // PT_LOAD
		offset += uint64(len(s.data))
	}
	out.Write(notes.Bytes())
	for _, s := range segments {
		out.Write(s.data)
	}
	if path == "" {
		path = filepath.Join(os.TempDir(), fmt.Sprintf("scarp-run-%d.core", pid))
	}
	return path, os.WriteFile(path, out.Bytes(), 0o600)
}

// report asks `scarpc debug` where the program stopped: the frames and the values of the
// innermost frame.
func report(program, core, entry string, frames int) {
	if core == "" {
		return
	}
	if entry == "" {
		fmt.Fprintln(os.Stderr, "scarp-run: give --entry to see where it stopped")
		return
	}
	compiler := os.Getenv("SCARPC")
	if compiler == "" {
		self, _ := os.Executable()
		compiler = filepath.Join(filepath.Dir(self), "scarpc")
	}
	for _, args := range [][]string{
		{"debug", entry, "backtrace", "--binary", program, "--core", core, "--limit", fmt.Sprint(frames)},
		{"debug", entry, "values", "--binary", program, "--core", core},
	} {
		cmd := exec.Command(compiler, args...)
		cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "scarp-run: %s debug %s: %v\n", compiler, args[2], err)
		}
	}
}

func signalName(s syscall.Signal) string {
	names := map[syscall.Signal]string{syscall.SIGILL: "SIGILL (a run-time check failed)", syscall.SIGSEGV: "SIGSEGV",
		syscall.SIGFPE: "SIGFPE", syscall.SIGBUS: "SIGBUS", syscall.SIGABRT: "SIGABRT", syscall.SIGSYS: "SIGSYS",
		syscall.SIGTRAP: "SIGTRAP"}
	if name, ok := names[s]; ok {
		return name
	}
	return s.String()
}

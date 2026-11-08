// Shared helpers: file I/O, the diagnostic sentinel, character classes, number formatting, name
// lookup and alignment.
package base

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// errDiagnostic: a recorded diagnostic aborts
// the current phase and is caught by the driver.
var ErrDiagnostic = errors.New("Diagnostic")

// namedError is an error printed by its name (e.g. FileNotFound).
type namedError string

func (e namedError) Error() string { return string(e) }

var (
	errFileNotFound   = namedError("FileNotFound")
	errReadFailed     = namedError("ReadFailed")
	errSourceTooLarge = namedError("SourceTooLarge")
)

// appendNumber (decimal output).
func AppendNumber(output []byte, value int) []byte {
	return append(output, strconv.Itoa(value)...)
}

// readFile: whole-file read, 64 MiB limit.
func ReadFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return "", errFileNotFound
	}
	size := info.Size()
	if size > 67108864 {
		return "", errSourceTooLarge
	}
	data, err := os.ReadFile(path)
	if err != nil || int64(len(data)) != size {
		return "", errReadFailed
	}
	return string(data), nil
}

// realpath (C realpath semantics).
func Realpath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", errFileNotFound
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", errFileNotFound
	}
	return resolved, nil
}

// vb: byte at index, or 0 past the end.
func Vb(data string, index int) int {
	if index < len(data) {
		return int(data[index])
	}
	return 0
}

func HostDigit(c int) bool {
	return c >= '0' && c <= '9'
}

func Alpha(c int) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// hex 256 means not a hexadecimal digit.
func Hex(c int) int {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10
	}
	return 256
}

// vfindn finds the first item whose name matches.
func Vfindn[T any](items []T, name string, nameOf func(T) string) (T, bool) {
	for _, item := range items {
		if nameOf(item) == name {
			return item, true
		}
	}
	var zero T
	return zero, false
}

// vf_float_bits (f64 bit pattern).
func VfFloatBits(t string) (uint64, error) {
	v, err := strconv.ParseFloat(t, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0, err
	}
	return math.Float64bits(v), nil
}

// vf_float32_bits (f32 bit pattern).
func VfFloat32Bits(t string) (uint64, error) {
	v, err := strconv.ParseFloat(t, 32)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0, err
	}
	return uint64(math.Float32bits(float32(v))), nil
}

func Position(data string, offset int) (int, int) {
	if offset > len(data) {
		offset = len(data)
	}
	before := data[:offset]
	return strings.Count(before, "\n") + 1, offset - (strings.LastIndexByte(before, '\n') + 1) + 1
}

func AlignTo(value, alignment int) int {
	return (value + alignment - 1) / alignment * alignment
}

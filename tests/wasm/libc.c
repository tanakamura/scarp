/* The few functions of a C library the tests call, over WASI preview 1 (tests/wasm.py). WASI takes 32-bit addresses
   on wasm64 too: the tests' memory is far below 4 GiB. */
#include <stdarg.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define WASI(name) __attribute__((import_module("wasi_snapshot_preview1"), import_name(name)))
WASI("fd_write") int wasi_write(int, int, int, int);
WASI("fd_read") int wasi_read(int, int, int, int);
WASI("fd_close") int wasi_close(int);
WASI("path_open") int wasi_open(int, int, int, int, int, int64_t, int64_t, int, int);
WASI("args_sizes_get") int wasi_args_sizes(int, int);
WASI("args_get") int wasi_args(int, int);
WASI("proc_exit") _Noreturn void wasi_exit(int);

struct FILE { int fd; };
static FILE out = {1}, err = {2};
FILE *stdout = &out, *stderr = &err;

static char pending[4096];
static size_t held;

static void send(int fd, const char *data, size_t size) {
    while (size) {
        struct { uint32_t data, size; } part = {(uint32_t)(uintptr_t)data, (uint32_t)size};
        uint32_t done = 0;
        if (wasi_write(fd, (int)(uintptr_t)&part, 1, (int)(uintptr_t)&done)) __builtin_trap();
        data += done;
        size -= done;
    }
}

int fflush(FILE *f) { (void)f; send(1, pending, held); held = 0; return 0; }

static void put(int fd, const char *data, size_t size) {
    if (fd != 1) { send(fd, data, size); return; }
    for (size_t i = 0; i < size; i++) {
        if (held == sizeof pending) fflush(0);
        pending[held++] = data[i];
    }
}

/* 64 bits, as the programs of this repository declare it. */
int64_t write(int fd, const void *data, size_t size) { fflush(0); send(fd, data, size); return (int64_t)size; }
size_t fwrite(const void *data, size_t size, size_t count, FILE *f) { put(f->fd, data, size * count); return count; }
int fputs(const char *s, FILE *f) { put(f->fd, s, strlen(s)); return 0; }
int puts(const char *s) { put(1, s, strlen(s)); put(1, "\n", 1); return 0; }
int putchar(int c) { char b = (char)c; put(1, &b, 1); return (unsigned char)c; }
void exit(int status) { fflush(0); wasi_exit(status); }
int optind = 1;

/* Reading only, of a file under the first directory the runner opens (fd 3). */
FILE *fopen(const char *path, const char *mode) {
    (void)mode;
    while (*path == '/') path++;
    int fd = 0;
    if (wasi_open(3, 1, (int)(uintptr_t)path, (int)strlen(path), 0, 2, 0, 0, (int)(uintptr_t)&fd)) return 0;
    FILE *f = malloc(sizeof *f);
    f->fd = fd;
    return f;
}
size_t fread(void *data, size_t size, size_t count, FILE *f) {
    size_t want = size * count, got = 0;
    while (got < want) {
        struct { uint32_t data, size; } part = {(uint32_t)(uintptr_t)data + (uint32_t)got, (uint32_t)(want - got)};
        uint32_t done = 0;
        if (wasi_read(f->fd, (int)(uintptr_t)&part, 1, (int)(uintptr_t)&done) || !done) break;
        got += done;
    }
    return size ? got / size : 0;
}
int fclose(FILE *f) { return wasi_close(f->fd); }
int getrlimit(int what, uint64_t *limits) { (void)what; limits[0] = limits[1] = 1 << 20; return 0; }
int setrlimit(int what, uint64_t *limits) { (void)what; (void)limits; return 0; }
void abort(void) { fflush(0); __builtin_trap(); }

__attribute__((no_builtin)) void *memcpy(void *d, const void *s, size_t n) {
    for (size_t i = 0; i < n; i++) ((char *)d)[i] = ((const char *)s)[i];
    return d;
}
__attribute__((no_builtin)) void *memset(void *d, int c, size_t n) {
    for (size_t i = 0; i < n; i++) ((char *)d)[i] = (char)c;
    return d;
}
int memcmp(const void *a, const void *b, size_t n) {
    for (size_t i = 0; i < n; i++) {
        int d = ((const unsigned char *)a)[i] - ((const unsigned char *)b)[i];
        if (d) return d;
    }
    return 0;
}
__attribute__((no_builtin)) size_t strlen(const char *s) { size_t n = 0; while (s[n]) n++; return n; }

extern unsigned char __heap_base;
static uintptr_t heap;
void *malloc(size_t size) {
    if (!heap) heap = (uintptr_t)&__heap_base;
    heap = (heap + 15) & ~(uintptr_t)15;
    void *p = (void *)heap;
    heap += size;
    while (heap > (uintptr_t)__builtin_wasm_memory_size(0) * 65536)
        if (__builtin_wasm_memory_grow(0, 16) == (__SIZE_TYPE__)-1) return 0;
    return p;
}
void free(void *p) { (void)p; }

static void number(int fd, uint64_t v, unsigned base, int minus) {
    char b[24];
    int i = sizeof b;
    do b[--i] = "0123456789abcdef"[v % base]; while (v /= base);
    if (minus) b[--i] = '-';
    put(fd, b + i, sizeof b - i);
}

static int format(int fd, const char *f, va_list a) {
    for (; *f; f++) {
        if (*f != '%') { put(fd, f, 1); continue; }
        int wide = 0;
        for (f++; *f == 'l' || *f == 'z'; f++) wide += *f == 'z' ? (sizeof(size_t) == 8 ? 2 : 0) : (sizeof(long) == 8 ? 2 : 1);
        if (*f == 'd') {
            int64_t v = wide > 1 ? va_arg(a, long long) : va_arg(a, int);
            number(fd, v < 0 ? 0 - (uint64_t)v : (uint64_t)v, 10, v < 0);
        } else if (*f == 'u' || *f == 'x') {
            number(fd, wide > 1 ? va_arg(a, unsigned long long) : va_arg(a, unsigned), *f == 'x' ? 16 : 10, 0);
        } else if (*f == 's') {
            const char *s = va_arg(a, const char *);
            put(fd, s, strlen(s));
        } else if (*f == 'c') {
            char c = (char)va_arg(a, int);
            put(fd, &c, 1);
        } else if (*f == '%') {
            put(fd, "%", 1);
        } else {
            abort();
        }
    }
    return 0;
}
int printf(const char *f, ...) { va_list a; va_start(a, f); format(1, f, a); va_end(a); return 0; }
int fprintf(FILE *o, const char *f, ...) { va_list a; va_start(a, f); format(o->fd, f, a); va_end(a); return 0; }

/* main without parameters is __main_void, with two it is __main_argc_argv (docs/implementation_note/target-abi.md). */
__attribute__((weak)) int __main_argc_argv(int argc, char **argv) { (void)argc; (void)argv; abort(); }
__attribute__((weak)) int __main_void(void) {
    uint32_t count = 0, size = 0, at[16];
    static char *argv[17];
    if (wasi_args_sizes((int)(uintptr_t)&count, (int)(uintptr_t)&size) || count > 16) abort();
    wasi_args((int)(uintptr_t)at, (int)(uintptr_t)malloc(size));
    for (uint32_t i = 0; i < count; i++) argv[i] = (char *)(uintptr_t)at[i];
    return __main_argc_argv((int)count, argv);
}
__attribute__((export_name("_start"))) void _start(void) { exit(__main_void()); }

#define _GNU_SOURCE
#include <stddef.h>
#include <stdint.h>
#include <dirent.h>
#include <setjmp.h>
#include <sys/stat.h>
#include <sys/types.h>
#include <time.h>

/* External ABI facts, checked against this host's headers when linking examples. */
#if !defined(__x86_64__) || !defined(__GLIBC__) || defined(__ILP32__)
#error These recipes require Linux x86-64 glibc with the LP64 data model
#endif
_Static_assert(sizeof(size_t) == 8 && sizeof(ssize_t) == 8, "size types");
_Static_assert(sizeof(pid_t) == 4 && sizeof(mode_t) == 4, "pid/mode types");
_Static_assert(sizeof(struct stat) == 144 && _Alignof(struct stat) == 8, "stat buffer");
_Static_assert(offsetof(struct stat, st_mode) == 24, "stat mode offset");
_Static_assert(offsetof(struct dirent, d_name) == 19, "dirent name offset");
_Static_assert(sizeof(struct timespec) == 16 && _Alignof(struct timespec) == 8, "timespec");
_Static_assert(offsetof(struct timespec, tv_nsec) == 8, "timespec fields");
_Static_assert(sizeof(jmp_buf) == 200 && _Alignof(jmp_buf) == 8, "jmp_buf");

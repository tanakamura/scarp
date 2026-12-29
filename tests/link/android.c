/* What a C program on Android has of its own: threads, thread-local data, constructors, a weak name nobody defines, and
   data and functions of the C library by their address. */
#include <errno.h>
#include <math.h>
#include <pthread.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
static __thread int counted = 5; __thread long kept; static __thread char aligned[64] __attribute__((aligned(64)));
__attribute__((weak)) int nobody(int);
__attribute__((constructor)) static void first(void) { printf("constructor\n"); }
__attribute__((destructor)) static void last(void) { printf("destructor\n"); }
static void bye(void) { printf("atexit\n"); }
static void *work(void *p) { counted += *(int *)p; kept = counted; errno = 3; return (void *)(kept + errno + ((size_t)aligned & 63)); }
static int by_value(const void *a, const void *b) { return *(const char *)a - *(const char *)b; }
static double (*const functions[])(double) = {sin, cos, sqrt};
int main(int count, char **args) {
  pthread_t threads[4]; int numbers[4]; long sum = 0; double total = 0;
  for (int i = 0; i < 4; i++) { numbers[i] = i; pthread_create(&threads[i], 0, work, &numbers[i]); }
  for (int i = 0; i < 4; i++) { void *result; pthread_join(threads[i], &result); sum += (long)result; }
  for (int i = 0; i < 3; i++) total += functions[i](count);
  atexit(bye);
  char text[] = "dcba"; qsort(text, 4, 1, by_value);
  fprintf(stdout, "%ld %d %d %s %.4f %d %d\n", sum, counted, count, text, total, nobody != 0, environ != 0 && args[count] == 0);
  fflush(stdout); fputs("end\n", stderr); return 7; }

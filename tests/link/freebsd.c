#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <pthread.h>
#include <errno.h>
#include <math.h>
int write_(int);
extern char **environ; extern const char *__progname;
static __thread int tl = 5; __thread long tz;
__attribute__((constructor)) static void c1(void){ write_(1); }
int write_(int n){ printf("ctor %d\n", n); return n; }
__attribute__((destructor)) static void d1(void){ printf("dtor\n"); }
/* an old-fashioned one: only the start files call it */
static void old(void){ printf("old ctor\n"); }
static void (*const oldp)(void) __attribute__((section(".ctors"), used)) = old;
static void *th(void *p){ tl += *(int*)p; tz = tl; errno = 3; return (void*)(tz+errno); }
static void bye(void){ printf("atexit\n"); }
int main(int c, char **v){
  pthread_t t[4]; int k[4]; long sum=0;
  for(int i=0;i<4;i++){ k[i]=i; pthread_create(&t[i],0,th,&k[i]); }
  for(int i=0;i<4;i++){ void *r; pthread_join(t[i],&r); sum += (long)r; }
  atexit(bye); int n=0; for(char **e=environ;*e;e++) n += !strncmp(*e,"PROBE=",6);
  fprintf(stdout,"%ld %d %d %s %.4f env=%d\n", sum, tl, c, strrchr(__progname,'.')?"dot":__progname[0]?"named":"", sin(c), n);
  char *p = strdup("copy"); qsort(p,4,1,(int(*)(const void*,const void*))strcmp); fputs("end\n", stderr); return 7; }

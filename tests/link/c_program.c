/* What C asks of a link: constructors in order, thread-local data of its own and of a library, data and functions of a
   library in both directions, a weak name nobody defines, an ifunc, __start_ and __stop_ names, common symbols. */
#include <stdio.h>
#include <stdlib.h>
#include <errno.h>
#include <string.h>
#include <unistd.h>
#include <pthread.h>
extern char **environ;
static __thread int tl = 7; __thread int tz; extern __thread int other_tls;
extern int lib_data[3]; int lib_fn(int); int lib_cb(int (*)(int)); extern int (*lib_ptr)(int);
__attribute__((weak)) void nobody(void);
__attribute__((constructor(200))) static void c2(void){ puts("ctor200"); }
__attribute__((constructor(101))) static void c1(void){ puts("ctor101"); }
__attribute__((constructor)) static void c3(void){ puts("ctor"); }
__attribute__((destructor)) static void d1(void){ puts("dtor"); }
static int impl(int x){ return x*3; }
static int (*pick(void))(int){ return impl; }
int chosen(int) __attribute__((ifunc("pick")));
int (*chp)(int)=chosen;
int in_sect __attribute__((section("mysec"))) = 5; int in_sect2 __attribute__((section("mysec"))) = 6;
extern int __start_mysec[], __stop_mysec[];
int common_v[10];
static void *th(void*p){ tl+=1; tz+=2; other_tls+=5; errno=3; printf("th %d %d %d %d\n",tl,tz,other_tls,errno); return p; }
static void bye(void){ puts("atexit"); }
const char *const names[]={"x","y"};
int exported_to_lib(int x){ return x+1000; }
int main(int argc,char**argv){
  atexit(bye); pthread_t t; errno=9; pthread_create(&t,0,th,0); pthread_join(t,0);
  printf("%d %d %d %d\n",tl,tz,other_tls,errno);
  fprintf(stdout,"env %d\n", environ && environ[0]!=0);
  printf("%d %d %d\n",lib_data[1],lib_fn(4),lib_cb(impl)); printf("%d\n",lib_ptr==lib_fn);
  printf("weak %d ifunc %d %d\n",nobody!=0,chosen(5),chp(6));
  int s=0; for(int*p=__start_mysec;p<__stop_mysec;p++) s+=*p; printf("sect %d %s %d\n",s,names[1],common_v[3]);
  setvbuf(stdout,0,_IONBF,0); return 42; }

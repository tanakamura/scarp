/* Thread-local data whose zeroed part wants more alignment than the rest, in two threads. */
#include <stdio.h>
#include <errno.h>
#include <pthread.h>
__thread char c=5; __thread long big __attribute__((aligned(256))); __thread int k=9;
static void*t(void*p){ c++; big+=k; printf("%d %ld %d %d\n",c,big,k,(int)((unsigned long)&big%256)); return 0;}
int main(){ pthread_t h; pthread_create(&h,0,t,0); pthread_join(h,0); t(0); return errno=3; }

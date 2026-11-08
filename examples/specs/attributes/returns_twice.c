/* C ABI fixture for attributes/ok-1.scarp and ok-2.scarp.
 * The system header supplies the actual jump buffer layout and alignment.
 * SCARP calls _setjmp directly; do not wrap setjmp in a C function that returns
 * before the jump, since that would discard the saved invocation.
 */
#include <setjmp.h>

jmp_buf spec_context;
static int calls;

_Noreturn void spec_resume(void) { longjmp(spec_context, 2); }
int spec_before(void) { ++calls; return 40; }
int spec_count(void) { return calls; }

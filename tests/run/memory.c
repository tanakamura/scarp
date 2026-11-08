#include <stdint.h>
int64_t scarp_test_invoke(uint64_t address, int64_t value) {
    return ((int64_t (*)(int64_t))(uintptr_t)address)(value);
}

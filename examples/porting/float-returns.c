/* Poison the unrelated GP result register: float results belong in xmm0. */
float oracle32(void) {
    __asm__ volatile ("mov $0x12345678, %%eax" ::: "eax");
    return -3.5f;
}

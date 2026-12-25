# aobench

Ambient-occlusion renderer split over six files: `main.scarp` (camera, sampling, random
numbers, image memory), `math/lib.scarp` (Vec3 and libm), `scene/` (rays, spheres, plane,
intersection) and `ppm/lib.scarp` (PPM output through libc).

```sh
out/scarpc examples/aobench/main.scarp -o out/aobench.o && cc out/aobench.o -lm -o out/aobench
(cd out && ./aobench)     # writes out/aobench.ppm
```

`tests/aobench_reference.c` is an independent C version to compare the output with.

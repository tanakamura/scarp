# aobench

Ambient-occlusion renderer split over six files: `main.scarp` (camera, sampling, random
numbers, image memory), `math/lib.scarp` (Vec3 and libm), `scene/` (rays, spheres, plane,
intersection) and `ppm/lib.scarp` (PPM output through libc).

```sh
make aobench-run          # writes out/aobench.ppm
```

`tests/optimization.py` renders it against `tests/aobench_reference.c` and compares output and speed.

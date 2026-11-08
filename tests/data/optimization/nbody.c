/* N-body simulation of five planets; the same algorithm and operation order as nbody.scarp. */
#include <math.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef struct { double x, y, z, vx, vy, vz, mass; } Body;
#define COUNT 5
#define STEPS 10000000u
#define PI 3.141592653589793
#define DAYS_PER_YEAR 365.24

static void offset_momentum(Body *bodies, double solar) {
    double px = 0.0, py = 0.0, pz = 0.0;
    for (long i = 0; i < COUNT; i++) {
        Body *body = &bodies[i];
        px = px + body->vx * body->mass;
        py = py + body->vy * body->mass;
        pz = pz + body->vz * body->mass;
    }
    bodies->vx = -(px / solar);
    bodies->vy = -(py / solar);
    bodies->vz = -(pz / solar);
}

static void advance(Body *bodies, double dt) {
    for (long i = 0; i < COUNT; i++) {
        Body *left = &bodies[i];
        for (long j = i + 1; j < COUNT; j++) {
            Body *right = &bodies[j];
            double dx = left->x - right->x, dy = left->y - right->y, dz = left->z - right->z;
            double squared = (dx * dx + dy * dy) + dz * dz;
            double distance = sqrt(squared);
            double magnitude = dt / (squared * distance);
            double left_scale = right->mass * magnitude, right_scale = left->mass * magnitude;
            left->vx = left->vx - dx * left_scale;
            left->vy = left->vy - dy * left_scale;
            left->vz = left->vz - dz * left_scale;
            right->vx = right->vx + dx * right_scale;
            right->vy = right->vy + dy * right_scale;
            right->vz = right->vz + dz * right_scale;
        }
    }
    for (long k = 0; k < COUNT; k++) {
        Body *body = &bodies[k];
        body->x = body->x + dt * body->vx;
        body->y = body->y + dt * body->vy;
        body->z = body->z + dt * body->vz;
    }
}

static double energy(Body *bodies) {
    double total = 0.0;
    for (long i = 0; i < COUNT; i++) {
        Body *left = &bodies[i];
        double speed = (left->vx * left->vx + left->vy * left->vy) + left->vz * left->vz;
        total = total + (0.5 * left->mass) * speed;
        for (long j = i + 1; j < COUNT; j++) {
            Body *right = &bodies[j];
            double dx = left->x - right->x, dy = left->y - right->y, dz = left->z - right->z;
            double distance = sqrt((dx * dx + dy * dy) + dz * dz);
            total = total - (left->mass * right->mass) / distance;
        }
    }
    return total;
}

static void print_f64(double value) {
    uint64_t bits;
    memcpy(&bits, &value, 8);
    printf("%016llx\n", (unsigned long long)bits);
}

int main(void) {
    Body *bodies = malloc(COUNT * sizeof(Body));
    double solar = (4.0 * PI) * PI;
    bodies[0] = (Body){0.0, 0.0, 0.0, 0.0, 0.0, 0.0, solar};
    bodies[1] = (Body){4.84143144246472090, -1.16032004402742839, -0.103622044471123109,
                       0.00166007664274403694 * DAYS_PER_YEAR, 0.00769901118419740425 * DAYS_PER_YEAR,
                       -0.0000690460016972063023 * DAYS_PER_YEAR, 0.000954791938424326609 * solar};
    bodies[2] = (Body){8.34336671824457987, 4.12479856412430479, -0.403523417114321381,
                       -0.00276742510726862411 * DAYS_PER_YEAR, 0.00499852801234917238 * DAYS_PER_YEAR,
                       0.0000230417297573763929 * DAYS_PER_YEAR, 0.000285885980666130812 * solar};
    bodies[3] = (Body){12.8943695621391310, -15.1111514016986312, -0.223307578892655734,
                       0.00296460137564761618 * DAYS_PER_YEAR, 0.00237847173959480950 * DAYS_PER_YEAR,
                       -0.0000296589568540237556 * DAYS_PER_YEAR, 0.0000436624404335156298 * solar};
    bodies[4] = (Body){15.3796971148509165, -25.9193146099879641, 0.179258772950371181,
                       0.00268067772490389322 * DAYS_PER_YEAR, 0.00162824170038242295 * DAYS_PER_YEAR,
                       -0.0000951592254519715870 * DAYS_PER_YEAR, 0.0000515138902046611451 * solar};
    offset_momentum(bodies, solar);
    print_f64(energy(bodies));
    for (uint64_t step = 0; step < STEPS; step++) advance(bodies, 0.01);
    print_f64(energy(bodies));
    free(bodies);
    return 0;
}

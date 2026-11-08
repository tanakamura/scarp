/* Independent numerical oracle for the SCARP example. Never a compiler backend.
 * Keep the specified operation order; build with -ffp-contract=off, no fast math. */
#include <math.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>

typedef struct { double x, y, z; } Vec3;
typedef struct { Vec3 origin, direction; } Ray;
typedef struct { Vec3 center; double radius; } Sphere;
typedef struct { Vec3 point, normal; } Plane;
typedef struct { double distance; Vec3 point, normal; int found; } Hit;
static Vec3 vec3(double x, double y, double z) { return (Vec3){x,y,z}; }
static Vec3 add(Vec3 a, Vec3 b) { return vec3(a.x+b.x,a.y+b.y,a.z+b.z); }
static Vec3 sub(Vec3 a, Vec3 b) { return vec3(a.x-b.x,a.y-b.y,a.z-b.z); }
static Vec3 scale(Vec3 a, double b) { return vec3(a.x*b,a.y*b,a.z*b); }
static double dot(Vec3 a, Vec3 b) { return (a.x*b.x+a.y*b.y)+a.z*b.z; }
static Vec3 cross(Vec3 a, Vec3 b) {
    return vec3(a.y*b.z-a.z*b.y,a.z*b.x-a.x*b.z,a.x*b.y-a.y*b.x);
}
static Vec3 normalize(Vec3 a) { return scale(a,1.0/sqrt(dot(a,a))); }
static void sphere_intersect(const Sphere *s, const Ray *r, Hit *h) {
    Vec3 displacement=sub(r->origin,s->center), direction=r->direction;
    double radius=s->radius, projection=dot(displacement,direction);
    double constant=dot(displacement,displacement)-radius*radius;
    double discriminant=projection*projection-constant;
    if (discriminant<=0.0) return;
    double root=sqrt(discriminant), distance=-projection-root;
    if (distance<=0.0) distance=-projection+root;
    if (distance<=0.0 || distance>=h->distance) return;
    Vec3 point=add(r->origin,scale(direction,distance));
    *h=(Hit){distance,point,scale(sub(point,s->center),1.0/radius),1};
}
static void plane_intersect(const Plane *p, const Ray *r, Hit *h) {
    Vec3 normal=p->normal, direction=r->direction;
    double denominator=dot(direction,normal);
    if (denominator*denominator<0.000000000001) return;
    double distance=dot(sub(p->point,r->origin),normal)/denominator;
    if (distance<=0.0 || distance>=h->distance) return;
    *h=(Hit){distance,add(r->origin,scale(direction,distance)),normal,1};
}
static void intersect(const Sphere *s, const Plane *p, const Ray *r, Hit *h) {
    h->distance=1.0e17; h->found=0;
    for (unsigned i=0;i<3;i++) sphere_intersect(s+i,r,h);
    plane_intersect(p,r,h);
}
static double random_unit(uint32_t *r) {
    uint32_t s=*r; s^=s<<13; s^=s>>17; s^=s<<5; *r=s;
    return (double)s/4294967296.0;
}
static double ambient_occlusion(const Sphere *s, const Plane *p, const Hit *h, uint32_t *r) {
    Vec3 normal=h->normal, axis=vec3(0.0,0.0,1.0);
    if (normal.x*normal.x<0.36) axis=vec3(1.0,0.0,0.0);
    else if (normal.y*normal.y<0.36) axis=vec3(0.0,1.0,0.0);
    Vec3 tangent=normalize(cross(axis,normal)), bitangent=cross(normal,tangent);
    Vec3 origin=add(h->point,scale(normal,0.0001));
    Ray ray={origin,{0,0,0}}; Hit hit={0}; unsigned blocked=0;
    for (unsigned y=0;y<8;y++) for (unsigned x=0;x<8;x++) {
        double radial=random_unit(r), angular=random_unit(r), radius=sqrt(radial);
        double angle=(2.0*3.1415926535897932384626433832795)*angular;
        double lx=cos(angle)*radius, ly=sin(angle)*radius, lz=sqrt(1.0-radial);
        ray.direction=add(add(scale(tangent,lx),scale(bitangent,ly)),scale(normal,lz));
        intersect(s,p,&ray,&hit); if (hit.found) blocked++;
    }
    return 1.0-(double)blocked/(double)(8*8);
}
static unsigned char gray(double v) {
    if (v!=v) v=0.0;
    if (v<0.0) v=0.0;
    if (v>1.0) v=1.0;
    return (unsigned char)(v*255.0);
}
int main(int argc, char **argv) {
    unsigned width=argc>1?(unsigned)strtoul(argv[1],NULL,10):256, height=width;
    const char *output=argc>2?argv[2]:"reference.ppm";
    Sphere spheres[3]={{{-2.0,0.0,-3.5},0.5},{{-0.5,0.0,-3.0},0.5},{{1.0,0.0,-2.2},0.5}};
    Plane plane={{0.0,-0.5,0.0},{0.0,1.0,0.0}}; Ray ray={0}; Hit hit={0};
    uint32_t random=0x12345678; unsigned char *pixels=malloc((size_t)width*height*3);
    if (!pixels) abort();
    for (unsigned row=0;row<height;row++) for (unsigned column=0;column<width;column++) {
        double accumulated=0.0;
        for (unsigned sy=0;sy<2;sy++) for (unsigned sx=0;sx<2;sx++) {
            double sample_x=(double)column+((double)sx+0.5)/(double)2;
            double sample_y=(double)row+((double)sy+0.5)/(double)2;
            double cx=(((2.0*sample_x)/(double)width)-1.0)*((double)width/(double)height);
            double cy=1.0-(2.0*sample_y)/(double)height;
            ray.direction=normalize(vec3(cx,cy,-1.0));
            intersect(spheres,&plane,&ray,&hit);
            if (hit.found) accumulated+=ambient_occlusion(spheres,&plane,&hit,&random);
        }
        unsigned char pixel=gray(accumulated/(double)(2*2));
        size_t at=((size_t)row*width+column)*3;
        pixels[at]=pixel; pixels[at+1]=pixel; pixels[at+2]=pixel;
    }
    FILE *f=fopen(output,"wb"); if (!f) abort();
    fprintf(f,"P6\n%u %u\n255\n",width,height);
    if (fwrite(pixels,1,(size_t)width*height*3,f)!=(size_t)width*height*3) abort();
    if (fclose(f)) abort(); free(pixels); return 0;
}

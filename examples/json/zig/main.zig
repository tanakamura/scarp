const std = @import("std");
const dom = @import("dom.zig");
extern "c" fn fopen([*:0]const u8, [*:0]const u8) ?*anyopaque;
extern "c" fn fread(?[*]u8, usize, usize, ?*anyopaque) usize;
extern "c" fn fwrite(?[*]const u8, usize, usize, ?*anyopaque) usize;
extern "c" fn fclose(?*anyopaque) c_int;
extern "c" var stdin: ?*anyopaque;
extern "c" var stdout: ?*anyopaque;
extern "c" var stderr: ?*anyopaque;
extern "c" fn puts([*:0]const u8) c_int;
extern "c" fn fprintf(?*anyopaque, [*:0]const u8, ...) c_int;
extern "c" fn strcmp([*:0]const u8, [*:0]const u8) c_int;
extern "c" fn exit(c_int) noreturn;

pub export fn main(argc: c_int, argv: [*][*:0]u8) callconv(.c) c_int {
    if (argc < 2 or argc > 3) { _ = puts("usage: jsonfmt [--compact|--check] INPUT.json"); return 2; }
    var compact = false; var check = false; var path_i: usize = 1;
    if (argc == 3) { if (strcmp(argv[1], "--compact") == 0) compact = true else if (strcmp(argv[1], "--check") == 0) check = true else { _ = puts("jsonfmt: unknown option"); return 2; } path_i = 2; }
    const file = fopen(argv[path_i], "rb") orelse { _ = fprintf(stderr, "jsonfmt: cannot open input\n"); return 2; }; defer _ = fclose(file);
    var arena = std.heap.ArenaAllocator.init(std.heap.page_allocator); defer arena.deinit(); const a = arena.allocator(); var input: std.ArrayList(u8) = .empty;
    var chunk: [8192]u8 = undefined; while (true) { const n = fread(&chunk, 1, chunk.len, file); if (n == 0) break; input.appendSlice(a, chunk[0..n]) catch { _ = fprintf(stderr, "jsonfmt: out of memory\n"); return 2; }; if (input.items.len > dom.max_input) { _ = fprintf(stderr, "jsonfmt: input exceeds 32 MiB limit\n"); return 2; } }
    const parsed = dom.parse(a, input.items);
    const root = parsed.root orelse { const e = parsed.failure orelse error.InvalidJson; _ = fprintf(stderr, "jsonfmt: invalid JSON at byte %zu (%.*s)\n", parsed.offset, @as(c_int, @intCast(@errorName(e).len)), @errorName(e).ptr); return 1; };
    if (check) return 0;
    var w = dom.Writer{ .a = a, .compact = compact }; w.emit(root, 0) catch { _ = fprintf(stderr, "jsonfmt: out of memory\n"); return 2; }; w.out.append(a, '\n') catch return 2;
    if (fwrite(w.out.items.ptr, 1, w.out.items.len, stdout) != w.out.items.len) return 2;
    return 0;
}

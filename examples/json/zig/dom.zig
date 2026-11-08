const std = @import("std");
const Allocator = std.mem.Allocator;

pub const Kind = enum { null_value, boolean, number, string, array, object };
pub const Node = struct {
    kind: Kind,
    boolean: bool = false,
    bytes: []const u8 = "",
    first: ?*Node = null,
    last: ?*Node = null,
    next: ?*Node = null,
    key: []const u8 = "",
};
pub const Error = error{ InvalidJson, TooDeep, TooLarge, OutOfMemory };
pub const ParseResult = struct { root: ?*Node = null, failure: ?Error = null, offset: usize = 0 };
pub const max_depth: usize = 256;
pub const max_input: usize = 32 * 1024 * 1024;

const Parser = struct {
    a: Allocator, s: []const u8, i: usize = 0,
    fn ws(p: *Parser) void { while (p.i < p.s.len and (p.s[p.i] == ' ' or p.s[p.i] == '\n' or p.s[p.i] == '\r' or p.s[p.i] == '\t')) : (p.i += 1) {} }
    fn node(p: *Parser, k: Kind) Error!*Node { const n = p.a.create(Node) catch return error.OutOfMemory; n.* = .{ .kind = k }; return n; }
    fn copy(p: *Parser, b: []const u8) Error![]const u8 { return p.a.dupe(u8, b) catch error.OutOfMemory; }
    fn hex4(p: *Parser) Error!u21 {
        if (p.i + 4 > p.s.len) return error.InvalidJson;
        var x: u21 = 0; for (p.s[p.i .. p.i + 4]) |c| { const d: u21 = if (c >= '0' and c <= '9') c - '0' else if (c >= 'a' and c <= 'f') c - 'a' + 10 else if (c >= 'A' and c <= 'F') c - 'A' + 10 else return error.InvalidJson; x = x * 16 + d; }
        p.i += 4; return x;
    }
    fn putUtf8(out: *std.ArrayList(u8), a: Allocator, cp: u21) Error!void { var b: [4]u8 = undefined; const n = std.unicode.utf8Encode(cp, &b) catch return error.InvalidJson; out.appendSlice(a, b[0..n]) catch return error.OutOfMemory; }
    fn string(p: *Parser) Error![]const u8 {
        if (p.s[p.i] != '"') return error.InvalidJson; p.i += 1; var out: std.ArrayList(u8) = .empty;
        while (p.i < p.s.len) {
            const c = p.s[p.i];
            if (c == '"') { p.i += 1; return out.toOwnedSlice(p.a) catch error.OutOfMemory; }
            if (c < 0x20) return error.InvalidJson;
            if (c == '\\') { p.i += 1; if (p.i >= p.s.len) return error.InvalidJson; const e = p.s[p.i]; switch (e) {
                '"', '\\', '/' => out.append(p.a, e) catch return error.OutOfMemory,
                'b' => out.append(p.a, 8) catch return error.OutOfMemory, 'f' => out.append(p.a, 12) catch return error.OutOfMemory,
                'n' => out.append(p.a, 10) catch return error.OutOfMemory, 'r' => out.append(p.a, 13) catch return error.OutOfMemory, 't' => out.append(p.a, 9) catch return error.OutOfMemory,
                'u' => { p.i += 1; var cp = try p.hex4(); if (cp >= 0xd800 and cp <= 0xdbff) { if (p.i + 2 > p.s.len or p.s[p.i] != '\\' or p.s[p.i + 1] != 'u') return error.InvalidJson; p.i += 2; const lo = try p.hex4(); if (lo < 0xdc00 or lo > 0xdfff) return error.InvalidJson; cp = 0x10000 + ((cp - 0xd800) << 10) + (lo - 0xdc00); } else if (cp >= 0xdc00 and cp <= 0xdfff) return error.InvalidJson; try putUtf8(&out, p.a, cp); p.i -= 1; },
                else => return error.InvalidJson,
            } p.i += 1; } else { const n = std.unicode.utf8ByteSequenceLength(c) catch return error.InvalidJson; if (p.i + n > p.s.len or !std.unicode.utf8ValidateSlice(p.s[p.i .. p.i + n])) return error.InvalidJson; out.appendSlice(p.a, p.s[p.i .. p.i + n]) catch return error.OutOfMemory; p.i += n; }
        }
        return error.InvalidJson;
    }
    fn value(p: *Parser, depth: usize) Error!*Node {
        if (depth > max_depth) return error.TooDeep; p.ws(); if (p.i >= p.s.len) return error.InvalidJson; const c = p.s[p.i];
        if (c == 'n' or c == 't' or c == 'f') { const word: []const u8 = if (c == 'n') "null" else if (c == 't') "true" else "false"; if (!std.mem.startsWith(u8, p.s[p.i..], word)) return error.InvalidJson; p.i += word.len; const n = try p.node(if (c == 'n') .null_value else .boolean); n.boolean = c == 't'; return n; }
        if (c == '"') { const n = try p.node(.string); n.bytes = try p.string(); return n; }
        if (c == '[' or c == '{') { p.i += 1; const obj = c == '{'; const end: u8 = if (obj) '}' else ']'; const n = try p.node(if (obj) .object else .array); p.ws(); if (p.i < p.s.len and p.s[p.i] == end) { p.i += 1; return n; }
            while (true) { var child: *Node = undefined; if (obj) { if (p.i >= p.s.len or p.s[p.i] != '"') return error.InvalidJson; const key = try p.string(); p.ws(); if (p.i >= p.s.len or p.s[p.i] != ':') return error.InvalidJson; p.i += 1; child = try p.value(depth + 1); child.key = key; } else child = try p.value(depth + 1); if (n.last) |last| last.next = child else n.first = child; n.last = child; p.ws(); if (p.i >= p.s.len) return error.InvalidJson; if (p.s[p.i] == end) { p.i += 1; return n; } if (p.s[p.i] != ',') return error.InvalidJson; p.i += 1; p.ws(); }
        }
        const start = p.i; if (c == '-') p.i += 1; if (p.i >= p.s.len) return error.InvalidJson; if (p.s[p.i] == '0') { p.i += 1; if (p.i < p.s.len and std.ascii.isDigit(p.s[p.i])) return error.InvalidJson; } else { if (p.s[p.i] < '1' or p.s[p.i] > '9') return error.InvalidJson; while (p.i < p.s.len and std.ascii.isDigit(p.s[p.i])) : (p.i += 1) {} }
        if (p.i < p.s.len and p.s[p.i] == '.') { p.i += 1; const d = p.i; while (p.i < p.s.len and std.ascii.isDigit(p.s[p.i])) : (p.i += 1) {} if (p.i == d) return error.InvalidJson; }
        if (p.i < p.s.len and (p.s[p.i] == 'e' or p.s[p.i] == 'E')) { p.i += 1; if (p.i < p.s.len and (p.s[p.i] == '+' or p.s[p.i] == '-')) p.i += 1; const d = p.i; while (p.i < p.s.len and std.ascii.isDigit(p.s[p.i])) : (p.i += 1) {} if (p.i == d) return error.InvalidJson; }
        const n = try p.node(.number); n.bytes = try p.copy(p.s[start..p.i]); return n;
    }
};
pub fn parse(a: Allocator, s: []const u8) ParseResult {
    if (s.len > max_input) return .{ .failure = error.TooLarge, .offset = s.len };
    if (!std.unicode.utf8ValidateSlice(s)) return .{ .failure = error.InvalidJson, .offset = 0 };
    var p = Parser{ .a = a, .s = s };
    const n = p.value(0) catch |e| return .{ .failure = e, .offset = p.i };
    p.ws(); if (p.i != s.len) return .{ .failure = error.InvalidJson, .offset = p.i };
    return .{ .root = n, .offset = p.i };
}

pub fn append(parent: *Node, child: *Node) void { if (parent.last) |last| last.next = child else parent.first = child; parent.last = child; }
pub fn replaceMember(object: *Node, key: []const u8, replacement: *Node) bool {
    var previous: ?*Node = null; var current = object.first;
    while (current) |entry| : (current = entry.next) { if (std.mem.eql(u8, entry.key, key)) { replacement.key = entry.key; replacement.next = entry.next; if (previous) |p| p.next = replacement else object.first = replacement; if (object.last.? == entry) object.last = replacement; return true; } previous = entry; } return false;
}

test "DOM values can be edited" {
    var arena = std.heap.ArenaAllocator.init(std.testing.allocator);
    defer arena.deinit();
    const a = arena.allocator();
    const object = try a.create(Node); object.* = .{ .kind = .object };
    const first = try a.create(Node); first.* = .{ .kind = .number, .bytes = "1", .key = "a" }; append(object, first);
    const second = try a.create(Node); second.* = .{ .kind = .boolean, .boolean = true, .key = "b" }; append(object, second);
    const replacement = try a.create(Node); replacement.* = .{ .kind = .number, .bytes = "2" };
    try std.testing.expect(replaceMember(object, "a", replacement));
    try std.testing.expect(removeMember(object, "b"));
    const array = try a.create(Node); array.* = .{ .kind = .array };
    const item = try a.create(Node); item.* = .{ .kind = .null_value }; append(array, item);
    try std.testing.expectEqual(replacement, object.first.?);
    try std.testing.expectEqual(replacement, object.last.?);
    try std.testing.expectEqual(item, array.first.?);
}
pub fn removeMember(object: *Node, key: []const u8) bool {
    var previous: ?*Node = null; var current = object.first;
    while (current) |entry| { if (std.mem.eql(u8, entry.key, key)) { if (previous) |p| p.next = entry.next else object.first = entry.next; if (object.last.? == entry) object.last = previous; entry.next = null; return true; } previous = entry; current = entry.next; } return false;
}

pub const Writer = struct {
    a: Allocator, out: std.ArrayList(u8) = .empty, compact: bool,
    fn add(w: *Writer, s: []const u8) !void { try w.out.appendSlice(w.a, s); }
    fn indent(w: *Writer, d: usize) !void { for (0..d * 2) |_| try w.out.append(w.a, ' '); }
    fn quoted(w: *Writer, s: []const u8) !void { try w.out.append(w.a, '"'); for (s) |c| { switch (c) { '"' => try w.add("\\\""), '\\' => try w.add("\\\\"), 8 => try w.add("\\b"), 9 => try w.add("\\t"), 10 => try w.add("\\n"), 12 => try w.add("\\f"), 13 => try w.add("\\r"), 0...7, 11, 14...31 => { const h = "0123456789abcdef"; try w.add("\\u00"); try w.out.append(w.a, h[c >> 4]); try w.out.append(w.a, h[c & 15]); }, else => try w.out.append(w.a, c) } } try w.out.append(w.a, '"'); }
    pub fn emit(w: *Writer, n: *Node, d: usize) !void { switch (n.kind) { .null_value => try w.add("null"), .boolean => try w.add(if (n.boolean) "true" else "false"), .number => try w.add(n.bytes), .string => try w.quoted(n.bytes), .array, .object => { const obj = n.kind == .object; try w.out.append(w.a, if (obj) '{' else '['); var child = n.first; if (child != null and !w.compact) try w.out.append(w.a, '\n'); var first = true; while (child) |v| : (child = v.next) { if (!first) { try w.out.append(w.a, ','); if (!w.compact) try w.out.append(w.a, '\n'); } first = false; if (!w.compact) try w.indent(d + 1); if (obj) { try w.quoted(v.key); try w.out.append(w.a, ':'); if (!w.compact) try w.out.append(w.a, ' '); } try w.emit(v, d + 1); } if (!first and !w.compact) { try w.out.append(w.a, '\n'); try w.indent(d); } try w.out.append(w.a, if (obj) '}' else ']'); } } }
};

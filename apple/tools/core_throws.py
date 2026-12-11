#!/usr/bin/env python3
"""Writes (public, because CoreAPI is a public protocol) apple/Styli/Sources/CoreThrows.swift from gomobile's Mobile.objc.h.

gomobile declares a Go method that returns (T, error) as `- (T* _Nonnull)name:(...) error:(NSError**)error`. Because the
result is _Nonnull, Swift can't import it as `throws` and gives `name(_:error:) -> T` instead. This writes, for each such
method of MobileCore, a throwing overload with the Kotlin-side shape (`try core.name(a)`), so MobileCore meets StyliKit's
CoreAPI. Usage: core_throws.py path/to/Mobile.objc.h > apple/Styli/Sources/CoreThrows.swift
"""
import re, sys

TYPES = {"NSString*": "String", "NSData*": "Data", "long": "Int", "BOOL": "Bool", "double": "Double", "float": "Float",
         "int32_t": "Int32", "int64_t": "Int64", "int8_t": "Int8", "int16_t": "Int16", "uint8_t": "UInt8"}

def swift_type(t, nullable_ok=True):
    t = t.replace("_Nullable", "").replace("_Nonnull", "").strip()
    t = re.sub(r"\s+\*", "*", t)
    if t in TYPES:
        s = TYPES[t]
        return s + ("?" if t.endswith("*") and nullable_ok else "")
    if t.endswith("*"):
        return t[:-1] + ("?" if nullable_ok else "")
    raise SystemExit("unknown type: " + t)

def main(path):
    src = open(path).read()
    body = re.search(r"@interface MobileCore\b.*?@end", src, re.S).group(0)
    out = ["// Made by apple/tools/core_throws.py from gomobile's Mobile.objc.h; run it again when core/mobile gains a method.",
           "// Each method is a throwing form of the core's own: gomobile's `name(_:error:)` returns a value and fills an",
           "// NSError, because its result is _Nonnull and so can't be imported as `throws`.",
           "import Foundation", "import Stylicore", "", "extension MobileCore {"]
    for m in re.finditer(r"^- \((\w+\* _Nonnull)\)(.*?) error:\(NSError\* _Nullable\* _Nullable\)error;", body, re.M):
        ret = swift_type(m.group(1), nullable_ok=False)
        sig = m.group(2)
        parts = re.findall(r"(\w+):\(([^)]*)\)(\w+)", sig)
        name = parts[0][0]
        params, args = [], []
        for i, (label, typ, var) in enumerate(parts):
            v = "v%d" % i
            params.append(("_ " if i == 0 else label + " ") + v + ": " + swift_type(typ))
            args.append(v if i == 0 else label + ": " + v)
        objc = name
        split = re.match(r"^([a-z]\w*?)(For|With|To|From|In|At|By|Of|On|Into|Using)([A-Z]\w*)$", name)
        if split:  # Swift's importer splits at a preposition: idForPath(_:error:) is id(forPath:error:)
            objc = split.group(1)
            args[0] = split.group(2).lower() + split.group(3) + ": " + args[0]
        call = "%s(%s, error: &e)" % (objc, ", ".join(args))
        out.append("    public func %s(%s) throws -> %s {" % (name, ", ".join(params), ret))
        out.append("        var e: NSError?")
        out.append("        let r = %s" % call)
        out.append("        if let e { throw e }")
        out.append("        return r")
        out.append("    }")
    for m in re.finditer(r"^- \((\w+\* _Nonnull)\)(\w+):\(NSError\* _Nullable\* _Nullable\)error;", body, re.M):
        ret, name = swift_type(m.group(1), nullable_ok=False), m.group(2)
        out += ["    public func %s() throws -> %s {" % (name, ret), "        var e: NSError?", "        let r = %s(&e)" % name,
                "        if let e { throw e }", "        return r", "    }"]
    out.append("}")
    print("\n".join(out))

main(sys.argv[1])

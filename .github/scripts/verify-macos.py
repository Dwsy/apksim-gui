#!/usr/bin/env python3
import hashlib
import json
import plistlib
import struct
import sys
from pathlib import Path

ARM64 = 0x0100000C
MACOS_13 = 13 << 16
HASHES = {1: hashlib.sha1, 2: hashlib.sha256, 3: hashlib.sha256, 4: hashlib.sha384}
LOAD_DYLIBS = {0xC, 0x80000018, 0x8000001F, 0x20, 0x80000023}


def require(condition, message):
    if not condition:
        raise ValueError(message)


def sha256(data):
    return hashlib.sha256(data).hexdigest()


def text(data):
    return data.split(b"\0", 1)[0].decode()


def macho(path, kind):
    raw = path.read_bytes()
    magic, cpu, _, filetype, ncmd, cmdbytes, _, _ = struct.unpack_from("<8I", raw)
    require(magic == 0xFEEDFACF and cpu == ARM64 and filetype == kind, f"{path}: not a thin arm64 Mach-O of expected type")
    position = 32
    minimum, signature, install_id = None, None, None
    sections, links = {}, []
    for _ in range(ncmd):
        cmd, size = struct.unpack_from("<II", raw, position)
        require(size >= 8 and position + size <= 32 + cmdbytes, f"{path}: invalid load command")
        if cmd == 0x32:
            platform, minimum, sdk = struct.unpack_from("<III", raw, position + 8)
            require(platform == 1, f"{path}: not macOS")
        elif cmd == 0x24:
            minimum, sdk = struct.unpack_from("<II", raw, position + 8)
        elif cmd == 0x1D:
            signature = struct.unpack_from("<II", raw, position + 8)
        elif cmd == 0x19:
            segment = text(raw[position + 8:position + 24])
            nsect = struct.unpack_from("<I", raw, position + 64)[0]
            require(72 + 80 * nsect <= size, f"{path}: invalid segment sections")
            for i in range(nsect):
                base = position + 72 + i * 80
                name = text(raw[base:base + 16])
                length = struct.unpack_from("<Q", raw, base + 40)[0]
                offset = struct.unpack_from("<I", raw, base + 48)[0]
                flags = struct.unpack_from("<I", raw, base + 64)[0]
                if length and (flags & 0xFF) not in (1, 0xC, 0x12):
                    require(offset > 0 and offset + length <= len(raw), f"{path}: invalid section")
                    sections[(segment, name)] = sha256(raw[offset:offset + length])
        elif cmd in LOAD_DYLIBS or cmd == 0xD:
            offset = struct.unpack_from("<I", raw, position + 8)[0]
            name = text(raw[position + offset:position + size])
            if cmd == 0xD:
                install_id = name
            else:
                links.append(name)
        position += size
    require(minimum == MACOS_13, f"{path}: minimum macOS is not 13.0")
    require(signature is not None, f"{path}: code signature missing")
    offset, size = signature
    signature_blob = raw[offset:offset + size]
    magic, length, count = struct.unpack_from(">III", signature_blob)
    require(magic == 0xFADE0CC0 and length <= len(signature_blob), f"{path}: invalid signature superblob")
    directories = []
    for i in range(count):
        _, start = struct.unpack_from(">II", signature_blob, 12 + i * 8)
        magic, length = struct.unpack_from(">II", signature_blob, start)
        if magic != 0xFADE0C02:
            continue
        cd = signature_blob[start:start + length]
        _, _, _, flags, hash_offset, _, special, slots, code_limit = struct.unpack_from(">9I", cd)
        hs, ht, _, page = struct.unpack_from(">4B", cd, 36)
        require(flags & 2 and ht in HASHES and hs > 0 and page > 0, f"{path}: unsupported non-ad-hoc code directory")
        alg = HASHES[ht]
        step = 1 << page
        require(code_limit <= offset and slots == (code_limit + step - 1) // step and hash_offset + slots * hs <= len(cd), f"{path}: invalid signed code range")
        for slot in range(slots):
            actual = alg(raw[slot * step:min((slot + 1) * step, code_limit)]).digest()[:hs]
            expected = cd[hash_offset + slot * hs:hash_offset + (slot + 1) * hs]
            require(actual == expected, f"{path}: code page {slot} hash mismatch")
        directories.append((cd, alg, hs, hash_offset, special, slots))
    require(directories, f"{path}: no code directory found")
    return {"sha256": sha256(raw), "sections": sections, "links": sorted(links), "install_id": install_id,
            "directories": directories, "size": len(raw), "minimum_macos": "13.0"}


def special_hash(directory, slot, payload):
    cd, alg, size, offset, count, _ = directory
    if count < slot:
        return False
    return cd[offset - slot * size:offset - (slot - 1) * size] == alg(payload).digest()[:size]


def check_bridge(bridge):
    require(bridge["install_id"] == "@rpath/libapksim-live.dylib", "bridge install name mismatch")
    require(all(link.startswith(("/System/Library/Frameworks/", "/usr/lib/")) for link in bridge["links"]), "bridge depends on a non-system library")
    for framework in ("Cocoa.framework", "QuartzCore.framework", "IOSurface.framework"):
        require(any(framework in link for link in bridge["links"]), f"bridge missing {framework}")


def main():
    app = Path(sys.argv[1])
    original_path = Path(sys.argv[2])
    version = sys.argv[3]
    contents = app / "Contents"
    info_raw = (contents / "Info.plist").read_bytes()
    info = plistlib.loads(info_raw)
    require(info["CFBundleIdentifier"] == "dev.nsgo.apksimgui", "incorrect bundle ID")
    require(info["CFBundleExecutable"] == "apksim-gui", "incorrect executable")
    require(info["CFBundleShortVersionString"] == version, "incorrect bundle version")
    require(info["LSMinimumSystemVersion"] == "13.0", "incorrect macOS minimum")
    require((contents / "Resources" / "AppIcon.icns").is_file(), "application icon missing")
    binary = macho(contents / "MacOS" / "apksim-gui", 2)
    original = macho(original_path, 6)
    bridge = macho(contents / "Frameworks" / "libapksim-live.dylib", 6)
    for item in (original, bridge):
        check_bridge(item)
    require(original["sections"] == bridge["sections"] and original["links"] == bridge["links"], "signed native bridge code/data differs from pinned source binary")
    resources_raw = (contents / "_CodeSignature" / "CodeResources").read_bytes()
    resources = plistlib.loads(resources_raw)
    for directory in binary["directories"]:
        require(special_hash(directory, 1, info_raw), "main signature does not bind Info.plist")
        require(special_hash(directory, 3, resources_raw), "main signature does not bind CodeResources")
    entry = resources.get("files2", {}).get("Frameworks/libapksim-live.dylib")
    require(isinstance(entry, dict), "resource seal lacks native bridge")
    cdhashes = [alg(cd).digest()[:20] for cd, alg, _, _, _, _ in bridge["directories"]]
    sealed = entry.get("cdhash") in cdhashes or entry.get("hash2") == bytes.fromhex(bridge["sha256"])
    require(sealed, "bundle resource seal does not bind native bridge")
    print(json.dumps({"version": version, "application_architecture": "arm64",
                      "bridge_architecture": "arm64", "minimum_macos": "13.0",
                      "application_sha256": binary["sha256"], "original_bridge_sha256": original["sha256"],
                      "signed_bridge_sha256": bridge["sha256"], "bridge_sections_verified": len(bridge["sections"]),
                      "code_directory_pages": {"app": binary["directories"][0][5], "bridge": bridge["directories"][0][5]},
                      "app_signature": "adhoc; page and resource hashes verified",
                      "bridge_source": "pinned macOS-built arm64 dependency, unchanged code/data sections"}, indent=2))


if __name__ == "__main__":
    main()

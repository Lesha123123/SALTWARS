#!/usr/bin/env python3
"""Exercise the playable archive assembly/packing without Go builds or network."""
import importlib.util
import os
from pathlib import Path
import sys
import tempfile
import zipfile

sys.dont_write_bytecode = True
root = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location("release330", root / "packaging/release330.py")
r = importlib.util.module_from_spec(spec)
spec.loader.exec_module(r)


def put(path, data):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(data)
    return path


def rejects(f, text):
    try:
        f()
    except ValueError as exc:
        assert text in str(exc), exc
    else:
        raise AssertionError(f"Expected refusal: {text}")


# Explicit user-facing manifest; changes to the archive require conscious edits.
expected = {
    "Windows/SALTWARS.exe", "Linux/saltwars-linux-amd64",
    "Start-Windows.cmd", "start-linux.sh",
    "Диагностика ПК/Collect-Hardware-Windows.cmd",
    "Диагностика ПК/collect-hardware-linux.sh",
    "Лицензии/GO-LICENSE.txt", "Лицензии/Manrope-OFL.txt", "Лицензии/MAP-CREDITS.md",
    "Полевой справочник.html", "VERSION.json", "manifest.json",
}
assert r.LAN_FILES == expected
assert set(r.LAUNCHERS) == {
    "packaging/Start-Windows.cmd", "packaging/start-linux.sh",
    "packaging/Collect-Hardware-Windows.cmd", "packaging/collect-hardware-linux.sh",
}
assert all(r.selected(name) for name in r.LAUNCHERS)
assert r.selected("docs/START.txt")  # Keep the manual in source/rebuild archives.
assert not r.selected("packaging/private.ps1")  # No unnecessary script allowlist expansion.

with tempfile.TemporaryDirectory(prefix="saltwars-lan-layout-") as temp:
    work = Path(temp)
    src, lan, goroot = [work / name for name in ("src", "lan", "goroot")]
    put(src / "web/assets/Manrope-OFL.txt", b"font license")
    put(src / "docs/MAP-CREDITS.md", b"map credits")
    put(goroot / "LICENSE", b"Go license")
    put(src / "docs/START.txt", b"documentation")
    put(src / "packaging/temporary.txt", b"not a runtime dependency")
    for name in r.LAUNCHERS:
        put(src / name, name.encode())
        if name.endswith(".sh"):
            (src / name).chmod(0o755)
    for name in r.TARGETS.values():
        put(lan / name, name.encode())
    r.stage_lan_support(src, lan, goroot)
    for name, target in r.LAUNCHERS.items():
        assert (lan / target).read_bytes() == (src / name).read_bytes()
        if name.endswith(".sh") and os.name == "posix":
            assert (lan / target).stat().st_mode & 0o111
    for name in ("Полевой справочник.html", "VERSION.json", "manifest.json"):
        put(lan / name, name.encode())
    r.verify_lan_layout(lan)
    assert (lan / "Лицензии/GO-LICENSE.txt").read_bytes() == b"Go license"
    assert (lan / "Лицензии/Manrope-OFL.txt").read_bytes() == b"font license"
    assert (lan / "Лицензии/MAP-CREDITS.md").read_bytes() == b"map credits"
    # Reject an accidental extra README, guide copy, hardware report, etc.
    extra = put(lan / "Как играть.txt", b"unwanted redundant document")
    rejects(lambda: r.verify_lan_layout(lan), "extra ['Как играть.txt']")
    extra.unlink()
    # Also refuse a release missing one platform's diagnostic launcher.
    report_launcher = lan / "Диагностика ПК/Collect-Hardware-Windows.cmd"
    data = report_launcher.read_bytes()
    report_launcher.unlink()
    rejects(lambda: r.verify_lan_layout(lan), "missing ['Диагностика ПК/Collect-Hardware-Windows.cmd']")
    put(report_launcher, data)
    r.verify_lan_layout(lan)
    output = work / "SALTWARS-layout-test.zip"
    prefix = "SALTWARS-TEST"
    r.pack(lan, output, prefix)
    with zipfile.ZipFile(output) as z:
        names = {name.removeprefix(prefix + "/") for name in z.namelist()}
        assert names == expected | {"SHA256SUMS"}
        assert z.testzip() is None
        hashes = dict(line.split("  ", 1)[::-1]
                      for line in z.read(prefix + "/SHA256SUMS").decode().splitlines())
        assert hashes == r.hash_tree(lan)
        z.extractall(work / "Распакованный архив")
    for name, digest in hashes.items():
        assert digest == r.digest(work / "Распакованный архив" / prefix / name)
print("PASS exact 12-file two-platform LAN manifest + checksum; optional diagnostic launchers; no manual/logs; verified clean ZIP extraction")

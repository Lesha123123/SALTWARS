#!/usr/bin/env python3
"""Build a clean offline LAN server pair on a Linux x64 build host.

Usage: python3 packaging/build-release.py /new/output/directory [--port 31930]
Tools: Python 3.10+ and local Go 1.24+. The game itself needs no interpreter.
No files from release/, QA profiles, .git, or developer env scripts are staged.
"""
from __future__ import annotations

import argparse
import hashlib
import http.client
import json
import os
from pathlib import Path
import posixpath
import re
import shutil
import signal
import struct
import subprocess as sp
import tempfile

ROOT = Path(__file__).resolve().parents[1]
PROGRAMS = {"windows": "Kald.exe", "linux": "kald-linux-amd64"}
# Deliberate allowlist: don't accidentally include editor backups, debug data,
# secret files, third-party packages or unreviewed content in an executable.
WEB = set("""
index.html app.js net.js game.js game-world.js player-color.js game.css lobby.css lore.js faction-visual.js replay.js
assets/mark.svg assets/wordmark.svg assets/delta.svg assets/plateau.svg assets/quarry.svg assets/dams.svg
assets/Manrope.ttf assets/Manrope-OFL.txt
assets/visual/forge.png assets/visual/drift.png assets/visual/prism.png assets/visual/neutral.png assets/visual/bastion.png assets/visual/dams-baked.png
""".split())
MIME = {".html": "text/html", ".js": "text/javascript", ".css": "text/css",
        ".svg": "image/svg+xml", ".png": "image/png", ".ttf": "font/ttf", ".txt": "text/plain"}
GO_ENV = dict(os.environ, GOAMD64="v1", GOARCH="amd64", GOOS="linux", CGO_ENABLED="0",
              GOENV="off", GOFLAGS="", GOWORK="off", GOTOOLCHAIN="local",
              GOPROXY="off", GOSUMDB="off", GOEXPERIMENT="")
BUILD = ["build", "-mod=readonly", "-buildvcs=false", "-trimpath", "-ldflags=-s -w"]


def require(cond, msg):
    if not cond:
        raise SystemExit(msg)


def sha(data):
    return hashlib.sha256(data).hexdigest()


def go(folder, *args, target="linux"):
    return sp.check_output(["go", *args], cwd=folder, env=dict(GO_ENV, GOOS=target),
                           text=True).strip()


def select_sources():
    files = [ROOT / "go.mod"]
    for folder in (ROOT, ROOT / "sim"):
        require(folder.is_dir() and not folder.is_symlink(), f"Not a source directory: {folder}")
        files.extend(p for p in sorted(folder.glob("*.go"))
                     if not p.name.endswith("_test.go") and not p.name.startswith((".", "_"))
                     and p.name != "netprofile.go")
    web = ROOT / "web"
    require(web.is_dir() and not web.is_symlink(), "Missing or linked web directory")
    assets = set()
    for path in web.rglob("*"):
        require(not path.is_symlink(), f"Linked web entry: {path.name}")
        if not path.is_dir():
            assets.add(path.relative_to(web).as_posix())
            files.append(path)
    require(assets == WEB, f"Unexpected or missing web entries: {sorted(assets ^ WEB)}")
    output = {}
    for p in sorted(files):
        rel = p.relative_to(ROOT).as_posix()
        require(p.is_file() and not p.is_symlink() and p.stat().st_size > 0, f"Invalid {rel}")
        output[rel] = p.read_bytes()
    check_refs(output)
    return output


def check_refs(source):
    # Guard the static links actually used here, including dynamic JS imports.
    # This is not a replacement for full browser checks with outside requests blocked.
    ref = re.compile(r'''(?:\b(?:href|src)\s*=\s*|\bfrom\s+|\bimport\s*\(\s*|\burl\(\s*)["']([^"']+)["']''')
    for name in sorted(WEB):
        if Path(name).suffix not in {".js", ".svg", ".css", ".html"}:
            continue
        body = source["web/" + name].decode("utf-8")
        for value in ref.findall(body):
            if value.startswith("#"):
                continue
            require(not re.match(r"^(?:[a-z][a-z0-9+.-]*:|//)", value, re.I),
                    f"Nonlocal reference in {name}: {value}")
            path = value.split("?")[0].split("#")[0]
            key = posixpath.normpath(posixpath.join(posixpath.dirname(name), path)).lstrip("/")
            require(key in WEB, f"Missing static item in {name}: {value}")


def check_binary(folder, target, binary, source):
    data = binary.read_bytes()
    if target == "windows":
        offset = struct.unpack_from("<I", data, 0x3c)[0]
        require(data[:2] == b"MZ" and data[offset:offset+6] == b"PE\0\0\x64\x86"
                and struct.unpack_from("<H", data, offset + 24)[0] == 0x20b
                and struct.unpack_from("<H", data, offset + 24 + 68)[0] == 3,
                "Not a PE32+ x64 console program")
    else:
        require(data[:6] == b"\x7fELF\x02\x01" and data[18:20] == b"\x3e\x00",
                "Not a little-endian ELF x64 program")
        base = struct.unpack_from("<Q", data, 32)[0]
        step, count = struct.unpack_from("<HH", data, 54)
        require(not any(struct.unpack_from("<I", data, base+i*step)[0] == 3
                        for i in range(count)), "Unexpected Linux runtime interpreter")
    for item in WEB:
        require(source["web/" + item] in data, f"Embedded content missing: {target}: {item}")
    buildinfo = go(folder, "version", "-m", str(binary))
    for value in ("GOOS="+target, "GOARCH=amd64", "GOAMD64=v1", "CGO_ENABLED=0", "-trimpath=true"):
        require(value in buildinfo, f"Missing build marker: {value}")
    require("\tdep\t" not in buildinfo and "\tbuild\tvcs" not in buildinfo, "Nonlocal dependency or VCS metadata")


def check_served(binary, source, port):
    # Exercise the actual staged Linux executable with an empty working
    # directory and no loose web tree. Direct connections, not HTTP proxies.
    with tempfile.TemporaryDirectory(prefix="contour-serve-") as empty:
        server = sp.Popen([str(binary), "-addr", f"127.0.0.1:{port}", "-open=false"],
                          cwd=empty, stdin=sp.DEVNULL, stdout=sp.PIPE, stderr=sp.STDOUT,
                          text=True, encoding="utf-8")
        try:
            # Verify the serving process really owns this port before issuing requests.
            lines = [server.stdout.readline() for _ in range(2)]
            require(f"http://127.0.0.1:{port}" in "".join(lines) and server.poll() is None,
                    f"Cannot start isolated server on port {port}: {''.join(lines)}")
            conn = http.client.HTTPConnection("127.0.0.1", port, timeout=4)
            try:
                for path in ["/"] + ["/"+name for name in sorted(WEB)]:
                    name = path[1:] or "index.html"
                    conn.request("GET", path)
                    r = conn.getresponse()
                    require(r.status == 200 and r.read() == source["web/"+name],
                            f"Missing or different served bytes: {path}")
                    require(r.headers.get_content_type() == MIME[Path(name).suffix], f"Wrong MIME: {path}")
                conn.request("GET", "/api/rules")
                r = conn.getresponse()
                rules = json.loads(r.read())
                require(r.status == 200 and {"ring", "delta"} <= {x["id"] for x in rules["maps"]}
                        and {"forge", "drift", "prism"} <= {x["id"] for x in rules["factions"]}
                        and not rules.get("urls"), "Unexpected game catalog/loopback address")
            finally:
                conn.close()
        finally:
            if server.poll() is None:
                server.send_signal(signal.SIGINT)
            try:
                server.wait(timeout=6)
            except sp.TimeoutExpired:
                server.kill()
                server.wait()
                raise
            server.stdout.close()
        require(server.returncode == 0, f"Linux smoke exited {server.returncode}")


def build(out, port):
    require(not out.exists(), "Use a fresh output directory to avoid overwriting a release.")
    require(1 <= port <= 65535, "Invalid loopback test port.")
    require(shutil.which("go"), "Local Go 1.24+ required on the build host.")
    source = select_sources()
    with tempfile.TemporaryDirectory(prefix="contour-source-") as tmp:
        folder = Path(tmp) / "src"
        stage = Path(tmp) / "out"
        stage.mkdir()
        for rel, data in source.items():
            dest = folder / rel
            dest.parent.mkdir(parents=True, exist_ok=True)
            dest.write_bytes(data)
        version, host, arch, goroot = go(folder, "env", "GOVERSION", "GOHOSTOS", "GOHOSTARCH", "GOROOT").splitlines()
        require((host, arch) == ("linux", "amd64"), "Build and test on Linux x64.")
        for target, name in PROGRAMS.items():
            package = json.loads(go(folder, "list", "-json", "-mod=readonly", "-buildvcs=false", ".", target=target))
            require(set(package.get("EmbedFiles", [])) == {"web/"+x for x in WEB},
                    "Embedded manifest differs from the checked web tree.")
            binary = stage / name
            go(folder, *BUILD, "-o", str(binary), ".", target=target)
            check_binary(folder, target, binary, source)
        check_served(stage / PROGRAMS["linux"], source, port)
        require(select_sources() == source, "Working tree changed while building. Wait for a freeze and retry.")
        shutil.copyfile(Path(goroot) / "LICENSE", stage / "GO-LICENSE.txt")
        (stage / "Manrope-OFL.txt").write_bytes(source["web/assets/Manrope-OFL.txt"])
        manifest = {
            "go": version, "targets": PROGRAMS, "arch": "amd64", "amd64": "v1",
            "cgo": False, "build": BUILD,
            "source_sha256": {k: sha(v) for k,v in sorted(source.items())},
            "binary_sha256": {x: sha((stage/x).read_bytes()) for x in PROGRAMS.values()},
            "checked": {"embedded_content_both_targets": len(WEB), "linux_loopback_asset_GETs": len(WEB)+1,
                        "linux_catalog": True, "linux_clean_shutdown": True, "windows_static_check": True,
                        "windows_runtime_checked_by_builder": False, "physical_lan_checked_by_builder": False},
        }
        (stage / "manifest.json").write_text(json.dumps(manifest, indent=2, sort_keys=True)+"\n", encoding="utf8")
        sums = {p.name: sha(p.read_bytes()) for p in sorted(stage.iterdir())}
        (stage / "SHA256SUMS").write_text("".join(f"{h}  {n}\n" for n,h in sums.items()), encoding="utf8")
        out.parent.mkdir(parents=True, exist_ok=True)
        shutil.copytree(stage, out)
        for name,expected in sums.items():
            require(sha((out/name).read_bytes())==expected, "Copy mismatch: "+name)
        print((out / "SHA256SUMS").read_text(), end="")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("out", type=Path)
    cli.add_argument("--port", type=int, default=31930, help="Local Linux asset-check port")
    args = cli.parse_args()
    build(args.out.resolve(), args.port)

#!/usr/bin/env python3
"""Build a portable LAN pair and a reproducible Full source archive.

--check-inputs stages and verifies inputs without Go builds, tests or ZIPs.
Never run from a dirty tracked tree or overwrite an existing release.
"""
from pathlib import Path, PurePosixPath
import argparse
import hashlib
import json
import os
import re
import shutil
import subprocess as sp
import sys
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
SOURCE_INPUTS = "SOURCE-INPUTS.json"
ATLAS_SUMS = "art/atlas-media-SHA256SUMS"
CATALOG_ICON_SUMS = "art/atlas-catalog-icons-SHA256SUMS.txt"
CATALOG_ICON_LOCK = "4ec144d0f5f343282864e908c2a932b678cb2ea3388f5bacb04634425f140cee"
DIRS = {"sim", "web", "packaging", "acceptance", "docs", "art"}
SUFFIXES = {".go", ".js", ".mjs", ".cjs", ".html", ".css", ".svg", ".png",
            ".webp", ".ttf", ".woff2", ".txt", ".md", ".py", ".sh", ".cmd"}
# These comparisons need historical Git objects and are not portable tests.
# Keep them in the project history; don't make an unpacked source ZIP depend on Git.
HISTORICAL_TESTS = {
    "acceptance/atlas-icon-sync.py", "acceptance/buran-visual.mjs",
    "acceptance/integrated-approved-visuals.mjs", "acceptance/iris-art-slots.py",
    "acceptance/welts-roster-visual.mjs", "acceptance/iris-charge-site.py",
    "acceptance/model-audit-assets.py", "acceptance/standard-evolution-assets.py",
}
TARGETS = {"windows": "Windows/SALTWARS.exe", "linux": "Linux/saltwars-linux-amd64"}
GO_ENV = dict(os.environ, GOAMD64="v1", GOARCH="amd64", GOOS="linux",
              CGO_ENABLED="0", GOENV="off", GOFLAGS="", GOWORK="off",
              GOTOOLCHAIN="local", GOPROXY="off", GOSUMDB="off", GOEXPERIMENT="",
              SALTWARS_METRICS_URL="off")


def require(ok, message):
    if not ok:
        raise ValueError(message)


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def json_bytes(obj):
    return (json.dumps(obj, ensure_ascii=False, sort_keys=True, indent=2) + "\n").encode()


def selected(name):
    p = PurePosixPath(name)
    if (p.is_absolute() or p.as_posix() != name or "\\" in name
            or any(x.startswith(".") for x in p.parts) or name in HISTORICAL_TESTS):
        return False
    if len(p.parts) == 1:
        return name in {"go.mod", "go.sum", "README.md"} or p.suffix == ".go"
    return p.parts[0] in DIRS and (p.suffix in SUFFIXES or name == ATLAS_SUMS)


def ordinary_file(root, name):
    require(selected(name), f"Invalid release source path: {name}")
    p = root
    for part in PurePosixPath(name).parts:
        p = p / part
        require(not p.is_symlink(), f"Linked release source: {name}")
    require(p.is_file(), f"Missing release source: {name}")
    return p


def git(root, *args):
    return sp.check_output(["git", *args], cwd=root, stderr=sp.DEVNULL)


def read_inputs(root):
    # A Git checkout owns the authoritative path list. Untracked files, old
    # generated VERSION/SHA256SUMS and hidden logs/credentials are never staged.
    if (root / ".git").exists():
        require(Path(os.fsdecode(git(root, "rev-parse", "--show-toplevel")).strip()).resolve()
                == root.resolve(), "Use the actual project root")
        require(not git(root, "status", "--porcelain", "--untracked-files=no").strip(),
                "Commit tracked changes before building a release")
        revision = git(root, "rev-parse", "HEAD").decode().strip()
        names = [os.fsdecode(x) for x in git(root, "ls-files", "-z").split(b"\0") if x]
        files = {name: digest(ordinary_file(root, name)) for name in sorted(set(names))
                 if selected(name)}
        inputs = {"schema": 1, "revision": revision, "files": files}
    else:
        # A Full source archive can be rebuilt offline without Git. Its
        # generated inventory enumerates the exact previously checked bytes.
        inputs = json.loads((root / SOURCE_INPUTS).read_text(encoding="utf-8"))
        require(inputs.get("schema") == 1 and isinstance(inputs.get("files"), dict)
                and re.fullmatch(r"[a-f0-9]{40}", inputs.get("revision", "")),
                "Invalid source inventory")
        files = inputs["files"]
        for name, value in files.items():
            require(re.fullmatch(r"[a-f0-9]{64}", value) and
                    digest(ordinary_file(root, name)) == value,
                    f"Source archive differs: {name}")
    required = {"go.mod", "main.go", "README.md", "web/edition.js", "web/game-world.js",
                "web/index.html", "web/encyclopedia.html", "web/assets/Manrope-OFL.txt",
                "packaging/release330.py", "packaging/encyclopedia.py", "packaging/Start-Windows.cmd",
                "packaging/start-linux.sh", "docs/START.txt", ATLAS_SUMS, CATALOG_ICON_SUMS}
    require(required <= files.keys(), "Incomplete release source inventory")
    return inputs


def hash_tree(folder):
    return {p.relative_to(folder).as_posix(): digest(p) for p in sorted(folder.rglob("*"))
            if p.is_file()}


def version(folder):
    s = (folder / "main.go").read_text(encoding="utf-8")
    matches = re.findall(r'^const appVersion = "([0-9]+\.[0-9]+\.[0-9]+)"$', s, re.M)
    require(len(matches) == 1, "Unrecognized appVersion")
    return matches[0]


def verify_atlas(folder):
    hd = folder / "web/assets/atlas"
    mobile = folder / "art/atlas-mobile"
    hd_names = {p.name for p in hd.glob("*.webp")}
    mobile_names = {p.name for p in mobile.glob("*.webp")}
    icon_names = {name for name in hd_names if name.startswith("ui-")}
    require(bool(icon_names) and bool(mobile_names) and hd_names - icon_names == mobile_names,
            "Approved HD/mobile atlas sets differ")
    index_match = re.search(r"^const index=(.*);\nconst embedded=",
                            (folder / "web/atlas-media.js").read_text(encoding="utf-8"), re.M)
    require(index_match, "Missing atlas media index")
    index = json.loads(index_match[1])
    refs = {value for entry in index.values() for value in [entry["poster"], *entry.get("views", [])]}
    require(all(re.fullmatch(r"\./assets/atlas/[a-z0-9_\-]+\.webp", value) for value in refs)
            and {PurePosixPath(value).name for value in refs} == mobile_names,
            "Atlas index does not match the approved poster set")
    css = (folder / "web/encyclopedia.css").read_text(encoding="utf-8")
    icon_refs = set(re.findall(r"\./assets/atlas/(ui-[a-z0-9_\-]+\.webp)", css))
    require(icon_refs == icon_names, "Atlas CSS icon paths differ")
    paths = {f"web/assets/atlas/{name}" for name in hd_names} | {
        f"art/atlas-mobile/{name}" for name in mobile_names}
    pairs = {}
    for line in (folder / ATLAS_SUMS).read_text(encoding="utf-8").splitlines():
        value, sep, name = line.partition("  ")
        require(sep and name in paths and name not in pairs and re.fullmatch(r"[a-f0-9]{64}", value),
                f"Invalid atlas manifest line: {line}")
        require(digest(folder / name) == value, f"Atlas checksum mismatch: {name}")
        pairs[name] = value
    require(pairs.keys() == paths, "Atlas manifest missing a poster or icon")
    return pairs, mobile_names


def verify_catalog_icons(folder):
    # The precise accepted material/geometry revision, not an elastic budget.
    lock = folder / CATALOG_ICON_SUMS
    require(digest(lock) == CATALOG_ICON_LOCK, "Approved catalog SVG lock differs")
    css = (folder / "web/encyclopedia.css").read_text(encoding="utf-8")
    refs = set(re.findall(r"\./(assets/(?:atlas/catalog-icons/logo-[a-z]+\.svg|research-icons/[a-z0-9_\-]+\.webp))", css))
    present = {p.relative_to(folder / "web").as_posix() for sub in ("assets/atlas/catalog-icons","assets/research-icons") for p in (folder / "web" / sub).iterdir()}
    locked = set()
    total = 0
    for row in lock.read_text(encoding="utf-8").splitlines():
        value, raw_size, name = row.split()
        require(name in refs and name not in locked and re.fullmatch(r"[a-f0-9]{64}", value), "Invalid catalog icon lock row")
        asset = folder / "web" / name
        size = int(raw_size)
        require(asset.is_file() and asset.stat().st_size == size and digest(asset) == value, f"Approved catalog icon changed: {name}")
        total += size
        locked.add(name)
    require(refs == present == locked and len(locked) == 21 and total == 214150,
            "Catalog icons must match the exact approved four logos and 17 painted research icons")


def stage_sources(root, dest, lite):
    inputs = read_inputs(root)
    dest.mkdir()
    for name, value in sorted(inputs["files"].items()):
        path = ordinary_file(root, name)
        out = dest / name
        out.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(path, out)
        require(digest(out) == value, f"Source changed during staging: {name}")
    require(read_inputs(root) == inputs, "Source freeze changed during staging")
    media, posters = verify_atlas(dest)
    verify_catalog_icons(dest)
    require((dest / "web/edition.js").read_text(encoding="utf-8").strip() == "export const lite=false;",
            "Expected canonical Full sources before choosing edition")
    if lite:
        visual = dest / "web/assets/visual"
        for path in [*visual.glob("ultra-*.png"), *visual.glob("*-stone.webp"), visual / "growth.png", visual / "sites.png"]:
            path.unlink()
        for path in sorted((dest / "art/lite").rglob("*")):
            if not path.is_file():
                continue
            rel = path.relative_to(dest / "art/lite")
            target = dest / "web/assets" / rel
            require(path.suffix == ".webp" and (target.is_file() or rel.as_posix() in
                    {"visual/sites.webp", "visual/growth.webp"}), f"Invalid Lite replacement: {rel}")
            shutil.copyfile(path, target)
        for name in sorted(posters):
            shutil.copyfile(dest / "art/atlas-mobile" / name, dest / "web/assets/atlas" / name)
            media[f"web/assets/atlas/{name}"] = media[f"art/atlas-mobile/{name}"]
        (dest / ATLAS_SUMS).write_text("".join(f"{h}  {p}\n" for p, h in sorted(media.items())), encoding="utf-8")
        verify_atlas(dest)
        (dest / "web/edition.js").write_text("export const lite=true;\n", encoding="utf-8")
        css = dest / "web/game.css"
        css.write_text(css.read_text(encoding="utf-8").replace("sites.png", "sites.webp")
                       .replace("growth.png", "growth.webp"), encoding="utf-8")
        main = dest / "main.go"
        # Preserve the machine-readable --version prefix; the human launch
        # banner has the separately approved game name.
        main.write_text(main.read_text(encoding="utf-8").replace('SALTWARS " + appVersion',
                       'SALTWARS Lite " + appVersion').replace('const appDisplayName = "Кальд"',
                       'const appDisplayName = "Кальд Lite"'), encoding="utf-8")
    return inputs, hash_tree(dest)


def output_paths(directory, release, lite):
    names = ["LAN"] if lite else ["LAN", "source"]
    paths = {name: directory / f"{release}-{name}.zip" for name in names}
    for path in paths.values():
        require(not path.exists() and not path.is_symlink(), f"Release already exists: {path}")
    return paths


def pack(folder, output, release):
    files = hash_tree(folder)
    require("SHA256SUMS" not in files, "Old checksum file in release staging")
    checks = "".join(f"{h}  {p}\n" for p, h in files.items())
    # Exclusive creation also guarantees no overwrite if another process
    # creates the destination between the preflight and this call.
    archive = zipfile.ZipFile(output, "x", compression=zipfile.ZIP_DEFLATED)
    try:
        with archive:
            for name in files:
                archive.write(folder / name, f"{release}/{name}")
            archive.writestr(f"{release}/SHA256SUMS", checks)
        with zipfile.ZipFile(output) as z:
            require(z.testzip() is None, "Archive integrity check failed")
    except BaseException:
        output.unlink()
        raise
    print(output, output.stat().st_size, digest(output))


def go_output(src, *args, target="linux"):
    return sp.check_output(["go", *args], cwd=src, env=dict(GO_ENV, GOOS=target))


def build_release(src, lan, inputs, sources, output_dir, lite):
    edition = "Lite" if lite else "Full"
    ver = version(src)
    release = f"SALTWARS-{ver}-{edition}"
    outputs = output_paths(output_dir, release, lite)
    sp.run(["go", "test", "-buildvcs=false", "-mod=readonly", "-p", "2", "./sim", ".",
            "-run", "^(TestEncyclopedia|TestAtlasMediaLazyStatic)", "-count=1"],
           cwd=src, env=GO_ENV, check=True)
    binaries = {}
    for platform, target in TARGETS.items():
        package = json.loads(go_output(src, "list", "-json", "-mod=readonly", "-buildvcs=false", ".", target=platform))
        require(set(package.get("EmbedFiles", [])) == {p for p in sources if p.startswith("web/")},
                f"Embedded web manifest mismatch: {platform}")
        exe = lan / target
        exe.parent.mkdir(parents=True, exist_ok=True)
        sp.run(["go", "build", "-mod=readonly", "-p", "4", "-trimpath", "-buildvcs=false",
                "-ldflags=-s -w", "-o", str(exe), "."], cwd=src,
               env=dict(GO_ENV, GOOS=platform), check=True)
        binaries[target] = digest(exe)
    binary = lan / TARGETS["linux"]
    expected = f"SALTWARS{' Lite' if lite else ''} {ver}"
    require(sp.check_output([str(binary), "--version"], env=GO_ENV, text=True).strip() == expected,
            "Binary version differs from release metadata")
    for name in ["Start-Windows.cmd", "start-linux.sh"]:
        shutil.copy2(src / "packaging" / name, lan / name)
    license_dir = lan / "Лицензии"
    license_dir.mkdir()
    goroot = Path(os.fsdecode(go_output(src, "env", "GOROOT")).strip())
    shutil.copy2(goroot / "LICENSE", license_dir / "GO-LICENSE.txt")
    shutil.copy2(src / "web/assets/Manrope-OFL.txt", license_dir)
    shutil.copy2(src / "docs/START.txt", lan / "Как играть.txt")
    export = lan.parent / "encyclopedia-export"
    sp.run([sys.executable, "-B", "packaging/encyclopedia.py", str(export),
            "--binary", str(binary), "--mobile-html", str(lan / "Полевой справочник.html")],
           cwd=src, env=GO_ENV, check=True)
    require(json.loads((export / "encyclopedia-data.json").read_text(encoding="utf-8"))["version"] == ver,
            "Encyclopedia version differs from built game")
    require(hash_tree(src) == sources, "Staged source changed while building")
    meta = dict(title="SALTWARS", edition=edition, version=ver, revision=inputs["revision"],
                compiler=go_output(src, "version").decode().strip(), binary_sha256=binaries)
    (lan / "VERSION.json").write_bytes(json_bytes(meta))
    (lan / "manifest.json").write_bytes(json_bytes(dict(meta, source_sha256=sources)))
    output_dir.mkdir(parents=True, exist_ok=True)
    if not lite:
        (src / SOURCE_INPUTS).write_bytes(json_bytes(inputs))
        (src / "VERSION.json").write_bytes(json_bytes(meta))
    pack(lan, outputs["LAN"], release)
    if not lite:
        pack(src, outputs["source"], release)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--lite", action="store_true")
    parser.add_argument("--check-inputs", action="store_true")
    parser.add_argument("--output-dir", type=Path, default=ROOT.parent)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="saltwars-release-") as work:
        src = Path(work) / "src"
        inputs, sources = stage_sources(ROOT, src, args.lite)
        if args.check_inputs:
            fingerprint = hashlib.sha256(json_bytes(sources)).hexdigest()
            print(f"PASS {version(src)} {'Lite' if args.lite else 'Full'}: revision {inputs['revision']}, "
                  f"{len(sources)} checked files, input SHA256 {fingerprint}; no builds or ZIPs")
            return
        build_release(src, Path(work) / "lan", inputs, sources, args.output_dir.resolve(), args.lite)


if __name__ == "__main__":
    main()

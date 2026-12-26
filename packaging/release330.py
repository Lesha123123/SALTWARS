#!/usr/bin/env python3
"""Build one portable LAN release with both graphics modes and a reproducible source archive.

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
MAP_CREDITS = "docs/MAP-CREDITS.md"
AUTHORED_MAPS = {
    "sim/authored_maps/aqueduct.json", "sim/authored_maps/gorges.json",
    "sim/authored_maps/pinnacle-grove.json",
}
ATLAS_SUMS = "art/atlas-media-SHA256SUMS"
CATALOG_ICON_SUMS = "art/atlas-catalog-icons-SHA256SUMS.txt"
ATLAS_EXTRA_SUMS = "art/atlas-440-extra-SHA256SUMS.txt"
ATLAS_EXTRA_LOCK = "328285eca36e8a80ddb6beda64c78898dcce9c3e69f1550dc308efe91d3e2f27"
CATALOG_ICON_LOCK = "7f76e99a36693e375448f33c3f981cf0dda6b4621569ad5ab1a9c369cbc6dc01"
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
# Diagnostics are separate, explicitly launched by the player. Keep them out of
# the game startup path, and use the same portable binaries rather than copies.
LAUNCHERS = {
    "packaging/Start-Windows.cmd": "Start-Windows.cmd",
    "packaging/start-linux.sh": "start-linux.sh",
    "packaging/Collect-Hardware-Windows.cmd": "Диагностика ПК/Collect-Hardware-Windows.cmd",
    "packaging/collect-hardware-linux.sh": "Диагностика ПК/collect-hardware-linux.sh",
}
LAN_GUIDE = "Полевой справочник.html"
LAN_FILES = set(TARGETS.values()) | set(LAUNCHERS.values()) | {
    "Лицензии/GO-LICENSE.txt", "Лицензии/Manrope-OFL.txt", "Лицензии/MAP-CREDITS.md", LAN_GUIDE,
    "VERSION.json", "manifest.json",
}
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
    return p.parts[0] in DIRS and (p.suffix in SUFFIXES or name in AUTHORED_MAPS or name in {ATLAS_SUMS, "art/atlas-race-scenes/MANIFEST.json", "art/atlas-race-scenes/geometry.json"})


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
        # A source archive can be rebuilt offline without Git. Its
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
                "packaging/release330.py", "packaging/encyclopedia.py",
                "docs/START.txt", MAP_CREDITS, ATLAS_SUMS, CATALOG_ICON_SUMS, ATLAS_EXTRA_SUMS} | LAUNCHERS.keys() | AUTHORED_MAPS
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
    # The exact approved 4.4.0 material: 14 unchanged research glyphs,
    # four unchanged logos and three explicitly authorized glyph adaptations.
    lock = folder / CATALOG_ICON_SUMS
    require(digest(lock) == CATALOG_ICON_LOCK, "Approved catalog image lock differs")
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
    require(refs == present == locked and len(locked) == 21 and total == 218530,
            "Catalog icons must match the exact approved four logos and 17 painted research icons")


def verify_atlas_supplemental(folder):
    # New 768px framed research drawings and item portraits, separate from
    # the legacy poster aliases and the pinned 192px game glyphs.
    root = folder / "web"
    source = (root / "atlas-media.js").read_text(encoding="utf-8")
    expected = {}
    for name, directory, count in (("researchIndex", "research-art", 17),
                                    ("objectIndex", "object-icons", 9)):
        match = re.search(rf"^const {name}=(.*);$", source, re.M)
        require(match, f"Missing {name}")
        mapping = json.loads(match[1])
        require(len(mapping) == count, f"Missing {name} IDs")
        for id, url in mapping.items():
            require(re.fullmatch(r"[a-z0-9_-]+:[a-z0-9_-]+", id) and
                    url == f"./assets/atlas/{directory}/{id.replace(':','-')}.webp",
                    f"Mismatched supplemental Atlas ID {id}")
            require(url[2:] not in expected, f"Duplicate Atlas image {url}")
            expected[url[2:]] = id
    present = {p.relative_to(root).as_posix() for d in ("research-art", "object-icons")
               for p in (root / "assets/atlas" / d).rglob("*") if p.is_file()}
    require(present == set(expected), "Supplemental Atlas asset inventory differs")
    lock = folder / ATLAS_EXTRA_SUMS
    require(digest(lock) == ATLAS_EXTRA_LOCK, "Approved supplemental Atlas lock differs")
    locked = set()
    for line in lock.read_text(encoding="ascii").splitlines():
        sha, size, name = line.split()
        asset = root / name
        require(name in expected and name not in locked and re.fullmatch(r"[a-f0-9]{64}",sha)
                and asset.stat().st_size == int(size) and digest(asset) == sha,
                f"Supplemental Atlas image changed: {name}")
        locked.add(name)
    require(locked == present, "Supplemental Atlas lock incomplete")


def verify_race_scene(folder):
    manifest = json.loads((folder / "art/atlas-race-scenes/MANIFEST.json").read_text(encoding="utf-8"))
    files = manifest["files"]
    root = folder / "web"
    paths = {x.relative_to(root).as_posix() for x in (root / "assets/atlas/race-scenes").rglob("*.webp")}
    css = (root / "atlas-scene.css").read_text(encoding="utf-8")
    refs = set(re.findall(r"\./(assets/atlas/race-scenes/(?:forge|drift|prism|bastion)/[a-z0-9-]+\.webp)", css))
    require(paths == refs == set(files), "Race scenes missing, unreferenced or outside manifest")
    for name, meta in files.items():
        asset = root / name
        require(asset.stat().st_size == meta["bytes"] and digest(asset) == meta["sha256"],
                f"Race scene checksum mismatch: {name}")


LITE_VARIANTS = {
    "visual/aqueduct.webp", "visual/aqueduct-mini.webp",
    "visual/gorges.webp", "visual/gorges-mini.webp",
    "visual/pinnacle-grove.webp", "visual/pinnacle-grove-mini.webp",
    "visual/delta-stone.webp", "visual/quarry-stone.webp", "visual/ring-stone.webp",
    "marten.webp", "velt.webp", "iris.webp", "ostov.webp", "menu-vortex.webp",
    "visual/sites.webp", "visual/growth.webp",
    "visual/dams-mini.webp", "visual/dams65.webp", "visual/dams77.webp",
    "visual/delta-mini.webp", "visual/delta65.webp", "visual/delta77.webp", "visual/delta89.webp",
    "visual/quarry-mini.webp", "visual/quarry65.webp", "visual/quarry77.webp",
    "visual/reservoir-mini.webp", "visual/reservoir.webp", "visual/reservoir-standard.webp",
    "visual/ring-mini.webp", "visual/ring65.webp", "visual/ring77.webp", "visual/ring89.webp",
}


def stage_sources(root, dest):
    inputs = read_inputs(root)
    dest.mkdir()
    for name, value in sorted(inputs["files"].items()):
        path = ordinary_file(root, name)
        out = dest / name
        out.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(path, out)
        require(digest(out) == value, f"Source changed during staging: {name}")
    require(read_inputs(root) == inputs, "Source freeze changed during staging")
    require({p.relative_to(dest).as_posix() for p in (dest / "sim/authored_maps").glob("*.json")} == AUTHORED_MAPS,
            "Missing or unexpected authored maps")
    require(not (dest / "web/assets/lite").exists(), "Duplicate Lite asset tree")
    verify_atlas(dest)
    verify_catalog_icons(dest)
    verify_atlas_supplemental(dest)
    verify_race_scene(dest)
    # Both immutable variants remain in their exact original source paths.
    # Go embeds the Lite files under disjoint HTTP aliases; no copies or
    # changes to the game, artwork or JS are made during packaging.
    lite_dir = dest / "art/lite"
    lite_files = {p.relative_to(lite_dir).as_posix() for p in lite_dir.rglob("*") if p.is_file()}
    require(lite_files == LITE_VARIANTS, "Missing or unexpected Lite visual variants")
    for rel in lite_files:
        full = dest / "web/assets" / rel
        if rel in ("visual/sites.webp", "visual/growth.webp"):
            full = full.with_suffix(".png")
        require(full.is_file() and digest(full) != digest(lite_dir / rel), f"Missing distinct Full/Lite asset: {rel}")
    require((dest / "web/edition.js").is_file(), "Missing runtime graphics preferences")

    return inputs, hash_tree(dest)


def output_paths(directory, release):
    names = ["LAN", "source"]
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


def stage_lan_support(src, lan, goroot):
    # The playable archive contains only entry points and runtime assets. Keep
    # the full user/developer documentation in the source archive, not here.
    for name, target in LAUNCHERS.items():
        out = lan / target
        out.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(src / name, out)
    license_dir = lan / "Лицензии"
    license_dir.mkdir()
    shutil.copy2(goroot / "LICENSE", license_dir / "GO-LICENSE.txt")
    shutil.copy2(src / "web/assets/Manrope-OFL.txt", license_dir)
    shutil.copy2(src / MAP_CREDITS, license_dir)


def verify_lan_layout(lan):
    present = {p.relative_to(lan).as_posix() for p in lan.rglob("*") if p.is_file()}
    require(present == LAN_FILES,
            f"Unexpected playable archive layout: missing {sorted(LAN_FILES - present)}, "
            f"extra {sorted(present - LAN_FILES)}")


def build_release(src, lan, inputs, sources, output_dir):
    edition = "Universal"
    ver = version(src)
    release = f"SALTWARS-{ver}"
    outputs = output_paths(output_dir, release)
    # The staged tree is byte-identical to the checked source inventory.
    # Run the gate in the frozen source path so Go can reuse its test cache;
    # copying a large sim test package to a new path and recompiling it
    # consumes memory without testing different bytes.
    require(read_inputs(ROOT) == inputs and hash_tree(src) == sources, "Source freeze changed before tests")
    for package in ("./sim", "."):
        sp.run(["go", "test", "-mod=readonly", "-p", "1", package,
                "-run", "^(TestEncyclopedia|TestAtlasMediaLazyStatic|TestAtlasRaceSceneLazyStatic|TestAtlasBranchTreeStatic|TestUniversalGraphics)", "-count=1"],
               cwd=ROOT, env=GO_ENV, check=True)
    require(read_inputs(ROOT) == inputs and hash_tree(src) == sources, "Source freeze changed during tests")
    binaries = {}
    for platform, target in TARGETS.items():
        package = json.loads(go_output(src, "list", "-json", "-mod=readonly", "-buildvcs=false", ".", target=platform))
        require(set(package.get("EmbedFiles", [])) == {p for p in sources if p.startswith(("web/", "art/lite/", "art/atlas-mobile/"))},
                f"Embedded web manifest mismatch: {platform}")
        sim_package = json.loads(go_output(src, "list", "-json", "-mod=readonly", "-buildvcs=false", "./sim", target=platform))
        require({"sim/" + p for p in sim_package.get("EmbedFiles", [])} == AUTHORED_MAPS,
                f"Embedded map manifest mismatch: {platform}")
        exe = lan / target
        exe.parent.mkdir(parents=True, exist_ok=True)
        sp.run(["go", "build", "-mod=readonly", "-p", "1", "-trimpath", "-buildvcs=false",
                "-ldflags=-s -w", "-o", str(exe), "."], cwd=src,
               env=dict(GO_ENV, GOOS=platform), check=True)
        binaries[target] = digest(exe)
    binary = lan / TARGETS["linux"]
    expected = f"SALTWARS {ver}"
    require(sp.check_output([str(binary), "--version"], env=GO_ENV, text=True).strip() == expected,
            "Binary version differs from release metadata")
    goroot = Path(os.fsdecode(go_output(src, "env", "GOROOT")).strip())
    stage_lan_support(src, lan, goroot)
    export = lan.parent / "encyclopedia-export"
    sp.run([sys.executable, "-B", "packaging/encyclopedia.py", str(export),
            "--binary", str(binary), "--single-html", str(lan / LAN_GUIDE)],
           cwd=src, env=GO_ENV, check=True)
    require(json.loads((export / "encyclopedia-data.json").read_text(encoding="utf-8"))["version"] == ver,
            "Encyclopedia version differs from built game")
    require(hash_tree(src) == sources, "Staged source changed while building")
    meta = dict(title="SALTWARS", edition=edition, version=ver, revision=inputs["revision"],
                compiler=go_output(src, "version").decode().strip(), binary_sha256=binaries)
    (lan / "VERSION.json").write_bytes(json_bytes(meta))
    (lan / "manifest.json").write_bytes(json_bytes(dict(meta, source_sha256=sources)))
    output_dir.mkdir(parents=True, exist_ok=True)
    (src / SOURCE_INPUTS).write_bytes(json_bytes(inputs))
    (src / "VERSION.json").write_bytes(json_bytes(meta))
    verify_lan_layout(lan)
    pack(lan, outputs["LAN"], release)
    pack(src, outputs["source"], release)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check-inputs", action="store_true")
    parser.add_argument("--output-dir", type=Path, default=ROOT.parent)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="saltwars-release-") as work:
        src = Path(work) / "src"
        inputs, sources = stage_sources(ROOT, src)
        if args.check_inputs:
            fingerprint = hashlib.sha256(json_bytes(sources)).hexdigest()
            print(f"PASS {version(src)} Universal: revision {inputs['revision']}, "
                  f"{len(sources)} checked files, input SHA256 {fingerprint}; no builds or ZIPs")
            return
        build_release(src, Path(work) / "lan", inputs, sources, args.output_dir.resolve())


if __name__ == "__main__":
    main()

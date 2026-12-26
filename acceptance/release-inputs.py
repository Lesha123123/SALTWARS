#!/usr/bin/env python3
"""Offline packaging-input regression only: no compiled binary or archive."""
import importlib.util
import json
from pathlib import Path
import tempfile
import sys

sys.dont_write_bytecode = True
root = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location("release330", root / "packaging/release330.py")
r = importlib.util.module_from_spec(spec)
spec.loader.exec_module(r)


def rejects(f, text):
    try:
        f()
    except ValueError as exc:
        assert text in str(exc), exc
    else:
        raise AssertionError(f"Expected refusal: {text}")


# Cheap direct path policy tests (no risky files actually created).
for name in ("web/.env", "web/output.log", "web/secret.pem", "web/backup.zip",
             "web/../x.js", "web\\bad.js", "/etc/passwd", "VERSION.json",
             "SHA256SUMS", "acceptance/integrated-approved-visuals.mjs",
             "sim/authored_maps/char.json", "sim/authored_maps/secret.json"):
    assert not r.selected(name), name
for name in ("main.go", "web/edition.js", "art/atlas-media-SHA256SUMS", "docs/START.txt", "docs/MAP-CREDITS.md", *r.AUTHORED_MAPS, *r.LAUNCHERS):
    assert r.selected(name), name

with tempfile.TemporaryDirectory(prefix="release-input-test-") as work:
    work = Path(work)
    universal, fallback = (work / name for name in ("universal", "fallback"))
    inputs, hashes = r.stage_sources(root, universal)
    assert hashes == inputs["files"]
    assert r.LAUNCHERS.keys() <= hashes.keys()
    assert r.AUTHORED_MAPS | {r.MAP_CREDITS} <= hashes.keys()
    for name in r.AUTHORED_MAPS:
        assert (universal / name).read_bytes() == (root / name).read_bytes()
    assert not (universal / "web/assets/lite").exists()
    media, posters = r.verify_atlas(universal)
    assert len(posters) == 70
    for name in posters:
        hd, phone = f"web/assets/atlas/{name}", f"art/atlas-mobile/{name}"
        assert hd in hashes and phone in hashes and media[hd] == hashes[hd] and media[phone] == hashes[phone]
    for name in r.LITE_VARIANTS:
        assert f"art/lite/{name}" in hashes
    assert (universal / "web/assets/visual/growth.png").exists()
    assert (universal / "web/assets/visual/sites.png").exists()
    assert (universal / "web/assets/visual/ultra-forge.png").exists()
    assert r.version(universal) == r.version(root)
    assert (universal / "web/edition.js").read_bytes() == (root / "web/edition.js").read_bytes()
    # Verify a directory equivalent to unpacked source with generated
    # metadata; no Git history and no archive are required for exact rebuild.
    (universal / r.SOURCE_INPUTS).write_bytes(r.json_bytes(inputs))
    (universal / "VERSION.json").write_text("{}")
    (universal / "SHA256SUMS").write_text("historical generated output")
    (universal / "web/untracked-test-probe.js").write_text("// not a release input")
    inp3, hash3 = r.stage_sources(universal, fallback)
    assert inp3 == inputs and hash3 == hashes
    assert not (fallback / "web/untracked-test-probe.js").exists()
    assert not (fallback / "VERSION.json").exists()
    assert not (fallback / "SHA256SUMS").exists()
    # Corrupted content aborts rather than being silently rehashed.
    p = universal / "web" / "edition.js"
    p.write_text(p.read_text() + "// tamper\n")
    rejects(lambda: r.read_inputs(universal), "Source archive differs")
    # An existing ZIP destination must be refused without changing its bytes.
    out = work / f"SALTWARS-{r.version(root)}-LAN.zip"
    out.write_bytes(b"existing destination")
    rejects(lambda: r.output_paths(work, f"SALTWARS-{r.version(root)}"), "Release already exists")
    assert out.read_bytes() == b"existing destination"
    print(f"PASS exact {len(hashes)} universal staged files; "
          f"{len(posters)} matching Full/Lite posters, {len(r.LITE_VARIANTS)} Lite visual variants; "
          "archive-source fallback, corrupted inventory refusal, no-overwrite")

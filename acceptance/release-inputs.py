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
             "SHA256SUMS", "acceptance/integrated-approved-visuals.mjs"):
    assert not r.selected(name), name
for name in ("main.go", "web/edition.js", "art/atlas-media-SHA256SUMS", "docs/START.txt"):
    assert r.selected(name), name

with tempfile.TemporaryDirectory(prefix="release-input-test-") as work:
    work = Path(work)
    full, lite, fallback = (work / name for name in ("full", "lite", "fallback"))
    inputs, full_hashes = r.stage_sources(root, full, False)
    inputs2, lite_hashes = r.stage_sources(root, lite, True)
    assert inputs == inputs2
    assert full_hashes == inputs["files"]
    full_media, posters = r.verify_atlas(full)
    lite_media, posters2 = r.verify_atlas(lite)
    assert posters == posters2
    for name in posters:
        hd, phone = f"web/assets/atlas/{name}", f"art/atlas-mobile/{name}"
        assert full_media[phone] == lite_media[phone] == lite_media[hd]
    for name in full_media:
        if "/ui-" in name:
            assert lite_media[name] == full_media[name]
    assert not (lite / "web/assets/visual/growth.png").exists()
    assert not (lite / "web/assets/visual/sites.png").exists()
    for asset in ("growth.webp", "sites.webp"):
        assert lite_hashes[f"web/assets/visual/{asset}"] == full_hashes[f"art/lite/visual/{asset}"]
    for path in (full, lite):
        assert r.version(path) == r.version(root)
    assert (full / "web/edition.js").read_text().strip() == "export const lite=false;"
    assert (lite / "web/edition.js").read_text().strip() == "export const lite=true;"
    # Verify a directory equivalent to unpacked Full source with generated
    # metadata; no Git history and no archive are required for exact rebuild.
    (full / r.SOURCE_INPUTS).write_bytes(r.json_bytes(inputs))
    (full / "VERSION.json").write_text("{}")
    (full / "SHA256SUMS").write_text("historical generated output")
    (full / "web/untracked-test-probe.js").write_text("// not a release input")
    inp3, hash3 = r.stage_sources(full, fallback, False)
    assert inp3 == inputs and hash3 == full_hashes
    assert not (fallback / "web/untracked-test-probe.js").exists()
    assert not (fallback / "VERSION.json").exists()
    assert not (fallback / "SHA256SUMS").exists()
    # Corrupted content aborts rather than being silently rehashed.
    p = full / "web" / "edition.js"
    p.write_text(p.read_text() + "// tamper\n")
    rejects(lambda: r.read_inputs(full), "Source archive differs")
    # An existing ZIP destination must be refused without changing its bytes.
    out = work / f"SALTWARS-{r.version(root)}-Full-LAN.zip"
    out.write_bytes(b"existing destination")
    rejects(lambda: r.output_paths(work, f"SALTWARS-{r.version(root)}-Full", False), "Release already exists")
    assert out.read_bytes() == b"existing destination"
    print(f"PASS exact {len(full_hashes)} Full / {len(lite_hashes)} Lite staged files; "
          f"{len(posters)} matching posters, {len(full_media)-2*len(posters)} unchanged icons; "
          "archive-source fallback, corrupted inventory refusal, no-overwrite")

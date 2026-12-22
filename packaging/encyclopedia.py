#!/usr/bin/env python3
"""Build a static and optionally single-file SALTWARS encyclopedia from this checkout."""
import argparse
import base64
import json
import mimetypes
import re
import shutil
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
WEB = ROOT / "web"
MODULES = ("faction-visual.js", "lore.js", "edition.js")
ATLASES = ("forge.png", "drift.png", "prism.png", "bastion.png")
ASSETS = ("assets/mark.svg", "assets/wordmark.svg")
IMPORT = re.compile(r"(\bfrom\s+)(['\"])\./([a-z-]+\.js)\2")
CSS_URL = re.compile(r"url\((['\"])(\./assets/[^'\"]+)\1\)")


def data_url(body, content_type):
    return "data:" + content_type + ";base64," + base64.b64encode(body).decode("ascii")


def asset_url(name):
    kind = mimetypes.guess_type(name)[0]
    if not kind or not kind.startswith("image/"):
        raise ValueError(f"Unexpected image type: {name}")
    return data_url((WEB / name).read_bytes(), kind)


def exactly_once(source, old, new):
    if source.count(old) != 1:
        raise ValueError(f"Unexpected encyclopedia template: {old}")
    return source.replace(old, new, 1)


def static_files(export, output, single):
    raw = subprocess.check_output(export, cwd=ROOT, timeout=90)
    catalog = json.loads(raw)
    if catalog.get("schema") != 1 or not catalog.get("version") or not catalog.get("entries"):
        raise ValueError("Invalid game catalog export")
    # JSON in HTML must never be able to close its script element.
    payload = json.dumps(catalog, ensure_ascii=False, separators=(",", ":"), allow_nan=False).replace("<", "\\u003c")
    html = (WEB / "encyclopedia.html").read_text(encoding="utf-8")
    static = exactly_once(html, "<body>", '<body data-static data-catalog="./encyclopedia-data.json">')
    edition = (WEB / "edition.js").read_text(encoding="utf-8")
    ext = "webp" if re.search(r"\blite\s*=\s*true\b", edition) else "png"
    images = [*ASSETS, *("assets/visual/" + x for x in ATLASES),
              *("assets/visual/" + x + "." + ext for x in ("sites", "growth"))]
    for name in images:
        if not (WEB / name).is_file():
            raise ValueError(f"Missing atlas or icon: {name}")
    if single:
        def inline_import(match):
            filename = match[3]
            if filename not in MODULES:
                raise ValueError(f"Unmanaged import: {filename}")
            blob = data_url((WEB / filename).read_bytes(), "text/javascript")
            return match[1] + '"' + blob + '"'

        css = (WEB / "encyclopedia.css").read_text(encoding="utf-8")
        assets = set(images)
        def inline_img(match):
            name = match[2][2:]
            # CSS has both editions; the inactive sites/growth overrides are not loaded.
            if name in assets:
                return 'url("' + asset_url(name) + '")'
            if name in {f"assets/visual/{stem}.{other}"
                        for stem in ("sites", "growth") for other in ("webp", "png")}:
                return 'url("data:,")'
            raise ValueError(f"Unmanaged CSS image: {name}")

        css = CSS_URL.sub(inline_img, css)
        js = (WEB / "encyclopedia.js").read_text(encoding="utf-8")
        js, count = IMPORT.subn(inline_import, js)
        if count != len(MODULES) or re.search(r"</script\b", js, re.IGNORECASE):
            raise ValueError("Unexpected encyclopedia module graph")
        offline = exactly_once(html, "<body>", '<body data-static>\n<script id="encyclopedia-data" type="application/json">' + payload + "</script>")
        offline = exactly_once(offline, '<link rel="stylesheet" href="./encyclopedia.css">', "<style>\n" + css + "\n</style>")
        offline = exactly_once(offline, '<script src="./encyclopedia.js" type="module"></script>', '<script type="module">\n' + js + '\n</script>')
        for name in ASSETS:
            offline = offline.replace("./" + name, asset_url(name))
        offline = exactly_once(offline, '<meta charset="utf-8">', """<meta charset="utf-8">
  <meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline' data:; style-src 'unsafe-inline'; img-src data:; base-uri 'none'">""")
    # Require fresh output: never overwrite unrelated user files.
    output.mkdir(parents=True, exist_ok=False)
    (output / "index.html").write_text(static, encoding="utf-8")
    (output / "encyclopedia-data.json").write_text(payload + "\n", encoding="utf-8")
    (output / ".nojekyll").touch()
    for name in ("encyclopedia.js", "encyclopedia.css", *MODULES, *images):
        target = output / name
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(WEB / name, target)
    if single:
        with single.open("x", encoding="utf-8") as file:
            file.write(offline)
    print(f"SALTWARS {catalog['version']}: {len(catalog['entries'])} entries -> {output}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("out", type=Path, help="new directory for static hosting")
    parser.add_argument("--single-html", type=Path, help="also export one self-contained HTML file")
    parser.add_argument("--binary", type=Path, help="built from this exact checkout; default: go run")
    args = parser.parse_args()
    cmd = [str(args.binary.resolve())] if args.binary else ["go", "run", "."]
    static_files([*cmd, "-encyclopedia-json"], args.out.resolve(),
                 args.single_html.resolve() if args.single_html else None)


if __name__ == "__main__":
    main()

# Accepted Ostov evolution poster set

Approved final artist manifest SHA256 `a16bc11c21b56ae5f06e27dab92f67cabd014a4e71e0a300c7f1bc1ac290b5a0`. The existing canonical game export remains the only source of entry IDs, stats, requirements and text. This change adds nine original screen compositions for the ten current evolution IDs. The carrier evolution shares the existing native carrier unit's poster; no duplicate is stored.

* HD: exact approved 1920×1280 WebP bytes from the final V2 delivery. Hatch and flesh use V2; the other seven are the accepted V1 bytes retained unchanged in that V2 delivery.
* Lite: the same new compositions resized to 1080×720 using Lanczos and encoded in WebP quality 84 (method 6). No crop, generated embellishment, or old image replacement. The poster manifest locks each edition's bytes.
* 55 prior HD and corresponding 55 Lite posters, six bitmap UI icon sheets, the V4 layered tissue and 21 approved SVG symbols are unchanged. Hero and tree focus use the new cinematic art, small icons stay in research lists and comparisons; previously present fallback sprites remain available from the same existing source. No game-facing visual path or mechanics changes from this art-only integration.
* The built-in atlas and autonomous HTML use the same `web/atlas-media.js` stable ID mapping. There are 65 mapped record IDs and 64 unique poster paths. Unillustrated larvae/cocoons retain their existing legitimate fallback.

The `acceptance/atlas55-live.mjs`, `acceptance/atlas-catalog-icons.mjs` and `acceptance/ostov-v4-atlas.mjs` witnesses now require this exact expanded mapping and preserve their previous functional checks. The model-only historical pixel comparison needs the original Git parent, so remains in Git rather than a portable source ZIP. `TestModelAuditAssets` checks all real model paths of the actual Full/Lite edition and explicitly rejects omitted Full-only assets in Lite.

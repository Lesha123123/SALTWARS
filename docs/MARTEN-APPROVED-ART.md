# Marten: four native gameplay portraits
Isolated from f858d3daa08baa5482e80ccff573ab935ea0b3b9. Reference masters exactly equal four WebP files in SALTWARS-Art-18.zip: cinematic-forge-heavy-v2, suppressor-v3, bulwark-v1, scout-v2. No cinematic art edits.

* Heavy / Крушитель (slot 1): low faceted copper body, heavy tread edges, two charcoal front shapes with lean highlights.
* Suppressor / Залп (slot 11): two separately raised top modules, six inset graphic motifs on each, exposed front deck and dark track undercarriage.
* Bulwark / Заслон (slot 8): two shield halves approaching at the centre, hazard marks, visible bracket legs above a bronze dome.
* Scout / Искра (slot 4): narrow low runner, longer cockpit and tracks, rear aerial, round leading lamp.

The shared offline packer is byte-identical to the independently developed Buran packer git blob 3a7c730718a4eaf731fd97ff0c075011080a1afb. Bake a forge sheet with art/roster-bake.py (faction argument forge), then pass only these four slots to art/pack-roster-slot.py. No code in the server or simulation changed; no new renderer dependencies. The four matching cold Canvas fallback drawings are confined to the forge branch of drawDrone. The other route tests should allow the four deliberate changed traces during integration, not change unrelated ones.

## Checks on candidate
Decoded RGBA unchanged in all 8 other cells for **both** sizes; original indexed palettes/transparency and sheet dimensions unchanged. Normal 105,983→42,164 bytes, Ultra 334,439→123,051 bytes. Nonzero alpha remains inside each cell and the rotation-cache square on 16 headings at zoom 16, 30 and 59 (real radii .47/.4/.36/.3). The full atlas media, other unit/site sheets and simulation sources remain unchanged. Current encyclopedia's separate ui-forge icons will be synchronized independently.

Node acceptance/marten-art.mjs exercises actual cold sprite call and normal/ultra paintHull slot routing; acceptance/iris-levitation.mjs still passes. Both are Canvas-call checks, not browser pixel or FPS tests. Native contact viewed with original art, before/after, four headings and two real game scales; no live match screenshot available. Separate contact file “Мартен-четыре-модели.png”, SHA256 2796400b79b3572f4f5028ad20b9fe6ab0d94f934f63f53b70fdd2d78cc55ec3.

"""Draws ponds.svg: the indexed papers as salt ponds seen from above.

Each pond is one paper. Its area is the number of indexed texts. The larger the
share of theorems, algorithms and the like, the more it stands out.

    docker compose exec -T postgres psql -U saline saline -Atc "
      SELECT count(*), count(*) FILTER (WHERE name <> 'Paragraph')
      FROM statements GROUP BY paper_id" | python3 internal/api/web/ponds.py
"""

import pathlib
import random
import sys

WIDTH, HEIGHT, GAP = 1600, 240, 1.6
LIGHT = ["#e9eef7", "#d3deef", "#b5c8e6", "#92aedb", "#6e92cc", "#4f77ba", "#385fa5", "#28498a", "#1b356c", "#10234c"]
DARK = ["#1d2538", "#243050", "#2c3d68", "#345088", "#3f65a8", "#5480c6", "#739fe0", "#9abcf0", "#c3d8f8", "#edf3fd"]

papers = [tuple(map(int, line.split("|"))) for line in sys.stdin if line.strip()]
papers = [(total, marked / total) for total, marked in papers]
rng = random.Random(1)
papers.sort(key=lambda p: p[1] + rng.gauss(0, 0.035))  # Loose order, as in real ponds.

shapes = {}


def draw(papers, x, y, w, h):
    """Splits the area between the papers, always across its longer side."""
    if len(papers) == 1:
        share = papers[0][1]
        # Half of all papers have hardly any theorems, so the scale is not linear.
        shade = min(int(min(share / 0.55, 1) ** 0.6 * len(LIGHT)), len(LIGHT) - 1)
        w, h = max(w - GAP, 0.6), max(h - GAP, 0.6)
        shapes.setdefault(shade, []).append(f"M{x:.1f} {y:.1f}h{w:.1f}v{h:.1f}h-{w:.1f}z")
        return
    total = sum(t for t, _ in papers)
    target, first, n = total * rng.uniform(0.36, 0.64), 0, 0
    while n < len(papers) - 1 and (n == 0 or first + papers[n][0] / 2 < target):
        first += papers[n][0]
        n += 1
    part = first / total
    if w >= h:
        draw(papers[:n], x, y, w * part, h)
        draw(papers[n:], x + w * part, y, w * (1 - part), h)
    else:
        draw(papers[:n], x, y, w, h * part)
        draw(papers[n:], x, y + h * part, w, h * (1 - part))


draw(papers, 0, 0, WIDTH, HEIGHT)
rules = "".join(f".s{i}{{fill:{c}}}" for i, c in enumerate(LIGHT))
dark = "".join(f".s{i}{{fill:{c}}}" for i, c in enumerate(DARK))
style = f"<style>{rules}@media(prefers-color-scheme:dark){{{dark}}}</style>"
paths = "".join(f'<path class="s{shade}" d="{"".join(d)}"/>' for shade, d in sorted(shapes.items()))
svg = f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {WIDTH} {HEIGHT}" preserveAspectRatio="xMidYMid slice">{style}{paths}</svg>\n'
(pathlib.Path(__file__).parent / "ponds.svg").write_text(svg)
print(f"{len(papers)} papers, {len(svg):,} bytes")

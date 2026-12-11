#!/usr/bin/env python3
"""Builds the map outlines that geo map charts draw (core/internal/inkdraw/maps/*.map).

The source is Natural Earth (public domain, https://www.naturalearthdata.com), as GeoJSON:
    ne_110m_admin_0_countries.geojson        (the world, one region per country)
    ne_50m_admin_1_states_provinces.geojson  (Canada's provinces and territories, the US states)
Usage: python3 tools/maps/build.py COUNTRIES.geojson STATES.geojson OUT_DIR

Each map is projected here, once, so the tablet and the core draw exactly the same picture from plain numbers:
the world in Equal Earth (Antarctica left out), Canada in Statistics Canada's Lambert conformal conic, the US in
Albers with Alaska and Hawaii moved under the lower 48. Outlines are simplified (Douglas-Peucker) and specks dropped.

The file format, read by ChartMaps.kt and maps.go:
    styli-map 1 NAME WIDTH HEIGHT
    # comment lines
    R <tab> CODE <tab> NAME <tab> ALIAS|ALIAS|... <tab> LABEL_X <tab> LABEL_Y
    P <tab> X Y DX DY DX DY ...      one ring of the region above (whole numbers, y down, the first point absolute)
"""
import json
import math
import sys

TARGET = 10000  # the longer side of every map, in map units


def equal_earth(lon, lat):
    a1, a2, a3, a4 = 1.340264, -0.081106, 0.000893, 0.003796
    m = math.sqrt(3) / 2
    lam, phi = math.radians(lon), math.radians(lat)
    t = math.asin(m * math.sin(phi))
    t2 = t * t
    t6 = t2 * t2 * t2
    x = 2 * math.sqrt(3) * lam * math.cos(t) / (3 * (9 * a4 * t6 * t2 + 7 * a3 * t6 + 3 * a2 * t2 + a1))
    y = t * (a4 * t6 * t2 + a3 * t6 + a2 * t2 + a1)
    return x, y


def lambert(lat1, lat2, lon0, lat0):
    p1, p2 = math.radians(lat1), math.radians(lat2)
    n = math.log(math.cos(p1) / math.cos(p2)) / math.log(math.tan(math.pi / 4 + p2 / 2) / math.tan(math.pi / 4 + p1 / 2))
    f = math.cos(p1) * math.tan(math.pi / 4 + p1 / 2) ** n / n
    rho0 = f / math.tan(math.pi / 4 + math.radians(lat0) / 2) ** n

    def proj(lon, lat):
        rho = f / math.tan(math.pi / 4 + math.radians(max(-89.9, min(89.9, lat))) / 2) ** n
        th = n * math.radians(lon - lon0)
        return rho * math.sin(th), rho0 - rho * math.cos(th)
    return proj


def albers(lat1, lat2, lon0, lat0):
    p1, p2 = math.radians(lat1), math.radians(lat2)
    n = (math.sin(p1) + math.sin(p2)) / 2
    c = math.cos(p1) ** 2 + 2 * n * math.sin(p1)
    rho0 = math.sqrt(c - 2 * n * math.sin(math.radians(lat0))) / n

    def proj(lon, lat):
        rho = math.sqrt(c - 2 * n * math.sin(math.radians(lat))) / n
        th = n * math.radians(lon - lon0)
        return rho * math.sin(th), rho0 - rho * math.cos(th)
    return proj


def rings_of(geom):
    if geom is None:
        return []
    if geom['type'] == 'Polygon':
        return geom['coordinates']
    if geom['type'] == 'MultiPolygon':
        return [r for poly in geom['coordinates'] for r in poly]
    return []


def area(r):
    return abs(sum(r[i][0] * r[i - 1][1] - r[i - 1][0] * r[i][1] for i in range(len(r)))) / 2


def simplify(pts, tol):
    if len(pts) < 4:
        return pts
    keep = [False] * len(pts)
    keep[0] = keep[-1] = True
    stack = [(0, len(pts) - 1)]
    while stack:
        a, b = stack.pop()
        ax, ay = pts[a]
        bx, by = pts[b]
        dx, dy = bx - ax, by - ay
        ln = math.hypot(dx, dy)
        best, at = -1.0, -1
        for i in range(a + 1, b):
            px, py = pts[i]
            d = abs(dy * px - dx * py + bx * ay - by * ax) / ln if ln > 0 else math.hypot(px - ax, py - ay)
            if d > best:
                best, at = d, i
        if best > tol:
            keep[at] = True
            stack += [(a, at), (at, b)]
    return [p for p, k in zip(pts, keep) if k]


def norm_aliases(*names):
    out = []
    for n in names:
        if n and isinstance(n, str) and n != '-99' and n not in out:
            out.append(n)
    return out


# Names people often type that Natural Earth does not carry.
EXTRA = {
    'US': ['USA', 'US', 'America', 'United States'], 'GB': ['UK', 'Britain', 'Great Britain', 'England'],
    'RU': ['Russian Federation'], 'KR': ['Korea', 'Republic of Korea'], 'KP': ['DPRK'], 'CZ': ['Czech Republic'],
    'CI': ['Ivory Coast'], 'CD': ['DRC', 'Congo-Kinshasa'], 'CG': ['Congo-Brazzaville'], 'MM': ['Burma'],
    'TR': ['Turkiye'], 'SZ': ['Swaziland'], 'MK': ['Macedonia'], 'TW': ['Republic of China'], 'CN': ["People's Republic of China", 'PRC'],
    'AE': ['UAE'], 'NL': ['Holland'], 'VA': ['Vatican'], 'BA': ['Bosnia'], 'DO': ['Dominican Rep.'],
    'QC': ['Quebec'], 'NL-CA': [], 'YT': ['Yukon Territory'], 'NT': ['NWT'], 'PE': ['PEI'],
    'DC': ['Washington DC', 'Washington D.C.', 'D.C.'],
}


def build(name, regions, out_dir, tol_frac):
    """regions: list of (code, name, aliases, rings[[(x,y)...]], label(x,y) or None), already projected (y up)."""
    xs = [x for r in regions for ring in r[3] for x, _ in ring]
    ys = [y for r in regions for ring in r[3] for _, y in ring]
    x0, x1, y0, y1 = min(xs), max(xs), min(ys), max(ys)
    k = TARGET / max(x1 - x0, y1 - y0)
    w, h = round((x1 - x0) * k), round((y1 - y0) * k)
    tol = tol_frac * TARGET
    lines = [f'styli-map 1 {name} {w} {h}',
             '# Outlines from Natural Earth (public domain, naturalearthdata.com), projected and simplified by tools/maps/build.py.']
    points = 0
    for code, rname, aliases, rings, label in sorted(regions, key=lambda r: r[1]):
        scr = [[((x - x0) * k, (y1 - y) * k) for x, y in ring] for ring in rings]
        big = max(scr, key=area)
        kept = []
        for ring in scr:
            if ring is not big and area(ring) < (tol * 3) ** 2:
                continue
            s = simplify(ring if ring[0] == ring[-1] else ring + [ring[0]], tol)
            s = [(round(x), round(y)) for x, y in s]
            s = [p for i, p in enumerate(s) if i == 0 or p != s[i - 1]]
            if len(s) >= 4:
                kept.append(s[:-1] if s[0] == s[-1] else s)
        if not kept:
            continue
        if label is None:
            bx = [x for x, _ in big]
            by = [y for _, y in big]
            lx, ly = (min(bx) + max(bx)) / 2, (min(by) + max(by)) / 2
        else:
            lx, ly = (label[0] - x0) * k, (y1 - label[1]) * k
        lines.append('\t'.join(['R', code, rname, '|'.join(a for a in aliases if a != rname and '\t' not in a and '|' not in a), str(round(lx)), str(round(ly))]))
        for ring in kept:
            nums = [ring[0][0], ring[0][1]]
            for (ax, ay), (bx, by) in zip(ring, ring[1:]):
                nums += [bx - ax, by - ay]
            points += len(ring)
            lines.append('P\t' + ' '.join(str(n) for n in nums))
    path = f'{out_dir}/{name}.map'
    with open(path, 'w', encoding='utf-8') as f:
        f.write('\n'.join(lines) + '\n')
    print(path, len(regions), 'regions', points, 'points')


def main():
    countries, states, out_dir = sys.argv[1:4]
    world = []
    for f in json.load(open(countries, encoding='utf-8'))['features']:
        p = f['properties']
        a2 = p['ISO_A2_EH'] if p['ISO_A2_EH'] != '-99' else p['ISO_A2']
        if a2 == 'AQ':
            continue
        code = a2 if a2 != '-99' else p['ADM0_A3']
        rings = [[equal_earth(lon, lat) for lon, lat in r] for r in rings_of(f['geometry'])]
        world.append((code, p['NAME'], norm_aliases(p['NAME_LONG'], p['ADMIN'], p['NAME_EN'], p['FORMAL_EN'], p['ABBREV'], p['ISO_A3_EH'], p['ADM0_A3'], a2, *EXTRA.get(code, [])),
                      rings, equal_earth(p['LABEL_X'], p['LABEL_Y'])))
    build('world', world, out_dir, 0.0011)

    st = json.load(open(states, encoding='utf-8'))['features']
    can = lambert(49, 77, -91.86666, 63.390675)
    canada = []
    for f in st:
        p = f['properties']
        if p['admin'] != 'Canada':
            continue
        code = p['postal']
        lab = (p['longitude'], p['latitude']) if p.get('longitude') is not None else None
        canada.append((code, p['name_en'] or p['name'], norm_aliases(p['name'], p['name_alt'], p['abbrev'], p['iso_3166_2'], code, *EXTRA.get(code, [])),
                       [[can(lon, lat) for lon, lat in r] for r in rings_of(f['geometry'])], can(*lab) if lab else None))
    build('canada', canada, out_dir, 0.0009)

    lower = albers(29.5, 45.5, -96, 37.5)
    ak = albers(55, 65, -154, 50)
    hi = albers(8, 18, -157, 3)
    usa, extra = [], {}
    for f in st:
        p = f['properties']
        if p['admin'] != 'United States of America':
            continue
        code = p['postal']
        rings = rings_of(f['geometry'])
        lab = (p['longitude'], p['latitude']) if p.get('longitude') is not None else None
        al = norm_aliases(p['name'], p['name_alt'], p['abbrev'], p['iso_3166_2'], code, *EXTRA.get(code, []))
        if code == 'HI':
            rings = [r for r in rings if min(lon for lon, _ in r) > -161]  # the main islands, not the specks out to Midway
        if code in ('AK', 'HI'):
            pj = ak if code == 'AK' else hi
            fix = (lambda lon: lon - 360 if lon > 0 else lon)
            extra[code] = (code, p['name'], al, [[pj(fix(lon), lat) for lon, lat in r] for r in rings], pj(fix(lab[0]), lab[1]) if lab else None)
        else:
            usa.append((code, p['name'], al, [[lower(lon, lat) for lon, lat in r] for r in rings], lower(*lab) if lab else None))
    lx = [x for r in usa for ring in r[3] for x, _ in ring]
    ly = [y for r in usa for ring in r[3] for _, y in ring]
    W = max(lx) - min(lx)

    def place(reg, width, left, bottom):
        xs = [x for ring in reg[3] for x, _ in ring]
        ys = [y for ring in reg[3] for _, y in ring]
        s = width / (max(xs) - min(xs))

        def m(x, y):
            return left + (x - min(xs)) * s, bottom + (y - min(ys)) * s
        lab = m(*reg[4]) if reg[4] else None
        return (reg[0], reg[1], reg[2], [[m(x, y) for x, y in ring] for ring in reg[3]], lab)
    if 'AK' in extra:
        usa.append(place(extra['AK'], 0.22 * W, min(lx), min(ly) - 0.06 * W))
    if 'HI' in extra:
        usa.append(place(extra['HI'], 0.15 * W, min(lx) + 0.25 * W, min(ly) - 0.01 * W))
    build('usa', usa, out_dir, 0.0008)


if __name__ == '__main__':
    main()

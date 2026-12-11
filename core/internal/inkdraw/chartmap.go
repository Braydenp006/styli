package inkdraw

import "math"

// ---- map ----
//
// A map chart shades regions (countries, provinces, states) by their value, from heat_low to heat_high as a heatmap
// does. Each category names a region by its name or code; the first series holds the values. Regions with no value
// are pale grey, and a category that names no region on the map is left out (the tablet's data window marks it red).

const (
	mapNoValue = 0xFFE6E6E6
	mapEdge    = 0xFFFFFFFF
	mapShadow  = 0xFFB0B0B0
)

// mapData is the value of each region the chart names (two rows naming one region add up), and the lowest and highest.
type mapData struct {
	value   map[int]float64
	lo, hi  float64
	unknown []int // categories that name no region
	geo     *geoMap
}

func mapDataOf(c *cht) mapData {
	d := mapData{value: map[int]float64{}, geo: mapNamed(c.mapName)}
	if len(c.series) == 0 {
		return d
	}
	for i, name := range c.categories {
		v, ok := c.series[0].at(i)
		if !ok {
			continue
		}
		r := d.geo.find(name)
		if r < 0 {
			d.unknown = append(d.unknown, i)
			continue
		}
		d.value[r] += v
	}
	first := true
	for _, v := range d.value {
		if first || v < d.lo {
			d.lo = v
		}
		if first || v > d.hi {
			d.hi = v
		}
		first = false
	}
	return d
}

// shadeOf is how far up the colour ramp v sits (0 the lowest, 1 the highest; 1 when all are the same).
func (d mapData) shadeOf(v float64) float64 {
	if d.hi <= d.lo {
		return 1
	}
	return (v - d.lo) / (d.hi - d.lo)
}

// mapFit is the scale and offset that put the map's own units in the middle of p, as large as fits, not stretched.
func mapFit(m *geoMap, p bx) (s, ox, oy float64) {
	s = math.Min((p.r-p.l)/m.w, (p.b-p.t)/m.h)
	return s, p.l + ((p.r-p.l)-m.w*s)/2, p.t + ((p.b-p.t)-m.h*s)/2
}

func regionPath(r geoRegion, s, ox, oy, dx, dy float64) Path {
	var path Path
	for _, ring := range r.rings {
		for i := 0; i+1 < len(ring); i += 2 {
			x, y := ox+ring[i]*s+dx, oy+ring[i+1]*s+dy
			if i == 0 {
				path.Move(x, y)
			} else {
				path.Line(x, y)
			}
		}
		path.Close()
	}
	return path
}

func (g *gfx) geoMap(c *cht, p bx) {
	f := g.f
	d := mapDataOf(c)
	s, ox, oy := mapFit(d.geo, p)
	if c.threeD { // the whole map lifted off the panel, with its shadow down and to the right
		dd := f * 0.35
		for _, r := range d.geo.regions {
			g.fill(regionPath(r, s, ox, oy, dd, dd), mapShadow)
		}
	}
	edge := math.Max(g.px, f*0.06)
	for i, r := range d.geo.regions {
		colour := uint32(mapNoValue)
		if v, ok := d.value[i]; ok {
			colour = heatColour(c, d.shadeOf(v))
		}
		path := regionPath(r, s, ox, oy, 0, 0)
		g.fill(path, colour)
		g.stroke(path, edge, col(mapEdge), nil)
	}
	if c.showValues {
		for i, r := range d.geo.regions {
			if v, ok := d.value[i]; ok {
				g.haloLabel(formatNum(v), ox+r.lx*s, oy+r.ly*s+f*0.25, f*0.7, 1, g.ink, false)
			}
		}
	}
}

// mapRamp is a map's legend: the colour ramp from the lowest value to the highest, numbered at both ends.
func (g *gfx) mapRamp(c *cht, box bx, column bool) {
	f := g.f
	d := mapDataOf(c)
	if len(d.value) == 0 {
		return
	}
	const steps = 24
	lo, hi := formatNum(d.lo), formatNum(d.hi)
	size := f * 0.8
	if column {
		// Upright, the highest at the top, the numbers beside it.
		h := math.Min(box.b-box.t, f*10)
		t := (box.t+box.b)/2 - h/2
		for k := range steps {
			y0 := t + h*float64(k)/steps
			g.rect(bx{box.l, y0, box.l + f*0.8, y0 + h/steps + g.px}, heatColour(c, 1-float64(k)/(steps-1)))
		}
		g.label(hi, box.l+f*1.2, t+f*0.3, size, 0, g.ink, false)
		g.label(lo, box.l+f*1.2, t+h, size, 0, g.ink, false)
		return
	}
	w := math.Min((box.r-box.l)*0.5, f*12)
	l := (box.l+box.r)/2 - w/2
	y := (box.t + box.b) / 2
	for k := range steps {
		x0 := l + w*float64(k)/steps
		g.rect(bx{x0, y - f*0.4, x0 + w/steps + g.px, y + f*0.4}, heatColour(c, float64(k)/(steps-1)))
	}
	g.label(lo, l-f*0.4, y+f*0.3, size, 2, g.ink, false)
	g.label(hi, l+w+f*0.4, y+f*0.3, size, 0, g.ink, false)
}

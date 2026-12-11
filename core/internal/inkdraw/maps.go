package inkdraw

import (
	"embed"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

// The outlines a map chart draws: the world's countries, Canada's provinces and territories, and the US states, already
// projected (see tools/maps/build.py) so the tablet and the core draw the same picture. The tablet reads the same files.

//go:embed maps/*.map
var mapFiles embed.FS

// MapNames are the maps there are, as a chart names them (its `map` field); an unknown or empty name is the world.
var MapNames = []string{"world", "canada", "usa"}

// mapTitle is how a map is named in words.
func mapTitle(name string) string {
	switch name {
	case "canada":
		return "Canada"
	case "usa":
		return "the United States"
	}
	return "the world"
}

type geoRegion struct {
	code, name string
	keys       []string // normalised names it answers to (see mapKey)
	lx, ly     float64  // where its label goes
	rings      [][]float64
}

type geoMap struct {
	w, h    float64
	regions []geoRegion
	byKey   map[string]int
}

var (
	mapsMu     sync.Mutex
	loadedMaps = map[string]*geoMap{}
)

// mapNamed is the map called name, read once; the world for a name there is none of.
func mapNamed(name string) *geoMap {
	known := false
	for _, n := range MapNames {
		known = known || n == name
	}
	if !known {
		name = "world"
	}
	mapsMu.Lock()
	defer mapsMu.Unlock()
	if m, ok := loadedMaps[name]; ok {
		return m
	}
	b, err := mapFiles.ReadFile("maps/" + name + ".map")
	var m *geoMap
	if err == nil {
		m = parseMap(string(b))
	}
	if m == nil {
		m = &geoMap{w: 1, h: 1, byKey: map[string]int{}}
	}
	loadedMaps[name] = m
	return m
}

// parseMap reads the format tools/maps/build.py writes; nil if the first line is not a map's.
func parseMap(s string) *geoMap {
	lines := strings.Split(s, "\n")
	head := strings.Fields(lines[0])
	if len(head) < 5 || head[0] != "styli-map" || head[1] != "1" {
		return nil
	}
	w, _ := strconv.ParseFloat(head[3], 64)
	h, _ := strconv.ParseFloat(head[4], 64)
	m := &geoMap{w: max(1, w), h: max(1, h), byKey: map[string]int{}}
	for _, ln := range lines[1:] {
		f := strings.Split(ln, "\t")
		switch {
		case f[0] == "R" && len(f) >= 6:
			lx, _ := strconv.ParseFloat(f[4], 64)
			ly, _ := strconv.ParseFloat(f[5], 64)
			r := geoRegion{code: f[1], name: f[2], lx: lx, ly: ly}
			for _, a := range append([]string{f[1], f[2]}, strings.Split(f[3], "|")...) {
				if k := mapKey(a); k != "" {
					r.keys = append(r.keys, k)
				}
			}
			m.regions = append(m.regions, r)
		case f[0] == "P" && len(f) >= 2 && len(m.regions) > 0:
			nums := strings.Fields(f[1])
			ring := make([]float64, 0, len(nums))
			var x, y float64
			for i := 0; i+1 < len(nums); i += 2 {
				dx, _ := strconv.ParseFloat(nums[i], 64)
				dy, _ := strconv.ParseFloat(nums[i+1], 64)
				x, y = x+dx, y+dy
				ring = append(ring, x, y)
			}
			r := &m.regions[len(m.regions)-1]
			r.rings = append(r.rings, ring)
		}
	}
	// Codes and names win over the other names when two regions share one (a code is checked first).
	for pass := range 2 {
		for i, r := range m.regions {
			for j, k := range r.keys {
				if (pass == 0) == (j < 2) {
					if _, taken := m.byKey[k]; !taken {
						m.byKey[k] = i
					}
				}
			}
		}
	}
	return m
}

// find is the region a category names (by code or name, ignoring case, accents, spaces and dots), or -1.
func (m *geoMap) find(s string) int {
	if i, ok := m.byKey[mapKey(s)]; ok {
		return i
	}
	return -1
}

// fold is the plain letter for an accented Latin one (the same table as the tablet's ChartMaps.kt).
var fold = map[rune]rune{
	'à': 'a', 'á': 'a', 'â': 'a', 'ã': 'a', 'ä': 'a', 'å': 'a', 'ā': 'a', 'ç': 'c', 'č': 'c', 'ć': 'c', 'è': 'e', 'é': 'e', 'ê': 'e',
	'ë': 'e', 'ē': 'e', 'ì': 'i', 'í': 'i', 'î': 'i', 'ï': 'i', 'ñ': 'n', 'ò': 'o', 'ó': 'o', 'ô': 'o', 'õ': 'o', 'ö': 'o', 'ø': 'o',
	'ō': 'o', 'š': 's', 'ś': 's', 'ù': 'u', 'ú': 'u', 'û': 'u', 'ü': 'u', 'ū': 'u', 'ý': 'y', 'ÿ': 'y', 'ž': 'z', 'ź': 'z', 'ż': 'z',
}

// mapKey is a name as it is matched: lower case, accents dropped, "&" read as "and", and only letters and digits kept.
func mapKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.ReplaceAll(s, "&", "and")) {
		if f, ok := fold[r]; ok {
			r = f
		}
		if r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

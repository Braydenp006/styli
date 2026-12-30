package tour

import "math"

// The syncing step's pictures after the first (docs/TOUR.md): where the atrium runs and how to turn it on, how to pair a
// device, and what happens day to day. Each is a pen sketch on the first picture's 342 by 452 grid; the apps and the web
// draw them with the same wobble, so they are drawn here once.

// Chart is one picture. Alt says what it shows, for a screen reader.
type Chart struct {
	Alt     string   `json:"alt"`
	Strokes []Stroke `json:"strokes"`
	Labels  []Label  `json:"labels"`
}

// Stroke is one line of the pen: x, y, x, y…, when it starts drawing (seconds), and whether it is in honey.
type Stroke struct {
	Pts   []float64 `json:"pts"`
	At    float64   `json:"at"`
	Honey bool      `json:"honey"`
}

// Label is a word written on the picture, centred on X, its baseline at Y. Look is "strong", "muted" or "honey".
type Label struct {
	Text string  `json:"text"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Size float64 `json:"size"`
	Look string  `json:"look"`
}

func line(p ...float64) []float64 { return p }

func box(x, y, w, h, r float64) []float64 {
	var p []float64
	for i, c := range [][2]float64{{x + w - r, y + r}, {x + w - r, y + h - r}, {x + r, y + h - r}, {x + r, y + r}} {
		for k := range 7 {
			a := (float64(i-1)*90 + float64(k)*15) * math.Pi / 180
			p = append(p, c[0]+r*math.Cos(a), c[1]+r*math.Sin(a))
		}
	}
	return append(p, p[0], p[1])
}

// arc runs from angle a to b (degrees, clockwise from the right) round a centre.
func arc(cx, cy, rx, ry, a, b float64) []float64 {
	var p []float64
	for k := range 21 {
		t := (a + (b-a)*float64(k)/20) * math.Pi / 180
		p = append(p, cx+rx*math.Cos(t), cy+ry*math.Sin(t))
	}
	return p
}

// curve is a quadratic Bézier from a to b, pulled towards c.
func curve(ax, ay, cx, cy, bx, by float64) []float64 {
	var p []float64
	for k := range 21 {
		t := float64(k) / 20
		u := 1 - t
		p = append(p, u*u*ax+2*u*t*cx+t*t*bx, u*u*ay+2*u*t*cy+t*t*by)
	}
	return p
}

func wave(x, y float64, n int) []float64 {
	var p []float64
	for k := range n*8 + 1 {
		p = append(p, x+float64(k)*2, y-4*math.Sin(float64(k)/8*math.Pi))
	}
	return p
}

// sketch gathers a chart's strokes; each starts a moment after the last, so the picture draws itself in order.
type sketch struct {
	c  Chart
	at float64
}

func (s *sketch) pen(honey bool, runs ...[]float64) {
	for _, r := range runs {
		s.c.Strokes = append(s.c.Strokes, Stroke{r, s.at, honey})
		s.at += 0.07
	}
}
func (s *sketch) ink(runs ...[]float64)   { s.pen(false, runs...) }
func (s *sketch) honey(runs ...[]float64) { s.pen(true, runs...) }
func (s *sketch) say(text string, x, y, size float64, look string) {
	s.c.Labels = append(s.c.Labels, Label{text, x, y, size, look})
}

// temple is the atrium's sign, 80 wide and 78 tall, its top at (x, y); k scales it.
func (s *sketch) temple(x, y, k float64) {
	at := func(p ...float64) []float64 {
		for i := range p {
			if i%2 == 0 {
				p[i] = x + p[i]*k
			} else {
				p[i] = y + p[i]*k
			}
		}
		return p
	}
	s.ink(at(-37, 26, 0, 0, 37, 26, -37, 26), at(-33, 32, 33, 32), at(-25, 36, -25, 66), at(-11, 36, -11, 66), at(11, 36, 11, 66),
		at(25, 36, 25, 66), at(-39, 70, 39, 70), at(-43, 76, 43, 76))
}

// symbol draws one of the pairing check's six signs, about 18 across, round (x, y).
func symbol(kind int, x, y float64) [][]float64 {
	switch kind {
	case 0: // sun
		r := [][]float64{arc(x, y, 5, 5, 0, 360)}
		for k := range 8 {
			a := float64(k) * math.Pi / 4
			r = append(r, line(x+7.5*math.Cos(a), y+7.5*math.Sin(a), x+10*math.Cos(a), y+10*math.Sin(a)))
		}
		return r
	case 1: // moon
		return [][]float64{append(arc(x, y, 9, 9, 60, 300), curve(x+4.5, y-7.8, x-6, y, x+4.5, y+7.8)...)}
	case 2: // star
		var p []float64
		for k := range 11 {
			r, a := 10.0, float64(k)*math.Pi/5
			if k%2 == 1 {
				r = 4.2
			}
			p = append(p, x+r*math.Sin(a), y-r*math.Cos(a))
		}
		return [][]float64{p}
	case 3: // heart
		return [][]float64{append(curve(x, y+9, x-16, y-4, x-5, y-8), append(curve(x-5, y-8, x-1, y-9, x, y-4), append(curve(x, y-4, x+1, y-9, x+5, y-8), curve(x+5, y-8, x+16, y-4, x, y+9)...)...)...)}
	case 4: // fish
		return [][]float64{append(curve(x-10, y, x-1, y-11, x+5, y), line(x+11, y-5, x+11, y+5)...), append(line(x+11, y+5, x+5, y), curve(x+5, y, x-1, y+11, x-10, y)...)}
	default: // leaf
		return [][]float64{append(curve(x-8, y+8, x-9, y-8, x+8, y-8), curve(x+8, y-8, x+9, y+8, x-8, y+8)...), line(x-10, y+10, x+3, y-3)}
	}
}

// Charts are the pictures for the syncing step's second, third and fourth points.
func Charts() []Chart {
	return []Chart{atriumChart(), pairChart(), dailyChart()}
}

// atriumChart: a computer that stays on, with Styli's first screen on it and the button that makes it the atrium.
func atriumChart() Chart {
	s := &sketch{c: Chart{Alt: "A sketch of a computer that stays plugged in. On its screen, Styli's first screen offers Join my atrium and, in honey, Make this the atrium. Beside it, a drive with a backup of its notes folder"}}
	s.ink(box(31, 26, 280, 196, 12), line(142, 222, 134, 252), line(200, 222, 208, 252), line(112, 254, 230, 254)) // the computer
	s.say("Set up Styli", 171, 66, 24, "strong")
	s.ink(box(81, 84, 180, 40, 9))
	s.say("Join my atrium", 171, 111, 21, "muted")
	s.at += 0.3
	s.honey(box(67, 142, 208, 50, 11), box(71, 146, 200, 42, 9))
	s.say("Make this the atrium", 171, 175, 24, "honey")
	s.at += 0.3
	s.ink(curve(230, 254, 268, 262, 268, 300), box(254, 300, 28, 24, 5), line(261, 324, 261, 334), line(275, 324, 275, 334)) // its plug
	s.say("it stays on", 268, 362, 24, "strong")
	s.honey(curve(128, 258, 84, 268, 74, 296), line(66, 287, 74, 298, 84, 290))
	s.ink(arc(74, 312, 32, 9, 0, 360), line(42, 312, 42, 346), line(106, 312, 106, 346), arc(74, 346, 32, 9, 180, 0), arc(74, 329, 32, 9, 180, 0)) // a drive
	s.say("back up its notes", 84, 384, 24, "strong")
	return s.c
}

// pairChart: four words read off the atrium and typed on the device, then the same six symbols on both.
func pairChart() Chart {
	s := &sketch{c: Chart{Alt: "A sketch in two parts. One: the atrium shows four words, and you type them on your phone. Two: both show the same six symbols, sun, moon, star, heart, fish and leaf"}}
	s.say("1", 22, 40, 30, "honey")
	s.ink(box(40, 22, 150, 118, 9), line(24, 144, 206, 144, 198, 154, 32, 154, 24, 144))
	for i, w := range []string{"amber", "river", "stone", "lark"} {
		s.say(w, 78+float64(i%2)*74, 72+float64(i/2)*40, 25, "honey")
	}
	s.say("on the atrium", 115, 180, 21, "muted")
	s.at += 0.3
	s.honey(curve(200, 82, 222, 66, 240, 82), line(230, 72, 241, 83, 228, 88))
	s.ink(box(250, 22, 70, 122, 11), line(276, 32, 294, 32))
	s.ink(box(258, 58, 54, 24, 5), wave(264, 71, 2), box(258, 92, 54, 24, 5), wave(264, 105, 2))
	s.say("type them here", 285, 180, 21, "muted")

	s.at += 0.3
	s.say("2", 22, 248, 30, "honey")
	s.ink(box(40, 226, 176, 92, 9), box(236, 218, 84, 112, 11))
	for i := range 6 {
		s.honey(symbol(i, 72+float64(i%3)*56, 254+float64(i/3)*38)...)
	}
	for i := range 6 {
		s.honey(symbol(i, 262+float64(i%2)*32, 242+float64(i/2)*32)...)
	}
	s.say("the same six on both?", 171, 366, 26, "strong")
	s.say("then it syncs by itself", 171, 398, 22, "muted")
	return s.c
}

// dailyChart: at home over Wi-Fi, away through a VPN, and with neither, writing goes on.
func dailyChart() Chart {
	s := &sketch{c: Chart{Alt: "A sketch of a house with the atrium in it, joined to a phone inside by Wi-Fi and to a laptop outside through a VPN. Below, a tablet with no signal, still being written on"}}
	s.ink(line(18, 92, 104, 22, 190, 92), line(34, 80, 34, 210, 174, 210, 174, 80)) // the house
	s.temple(78, 108, 0.82)
	s.honey(arc(108, 138, 14, 14, -40, 40), arc(108, 138, 24, 24, -40, 40)) // Wi-Fi
	s.ink(box(142, 118, 24, 42, 5), line(150, 125, 158, 125))
	s.say("home: Wi-Fi", 104, 238, 24, "strong")
	s.at += 0.3
	for k := range 6 { // the VPN, a dashed run to the laptop
		t := float64(k) / 6
		s.honey(curve(186+62*t, 140-26*math.Sin(math.Pi*t), 190+62*(t+.05), 140-26*math.Sin(math.Pi*(t+.05)), 186+62*(t+.1), 140-26*math.Sin(math.Pi*(t+.1))))
	}
	s.ink(box(252, 112, 70, 48, 6), line(242, 164, 332, 164, 326, 172, 248, 172, 242, 164))
	s.say("away: your VPN", 270, 204, 24, "strong")
	s.at += 0.3
	s.ink(box(96, 268, 120, 92, 10), wave(112, 296, 4), wave(112, 318, 3), wave(112, 340, 1), line(142, 340, 190, 292, 200, 300, 152, 346, 142, 340))
	s.ink(arc(262, 316, 26, 26, 215, 325), arc(262, 316, 15, 15, 215, 325), arc(262, 314, 3, 3, 0, 360), line(238, 332, 286, 284)) // no signal
	s.say("no signal: keep writing", 171, 392, 26, "strong")
	s.say("it catches up later", 171, 422, 22, "muted")
	return s.c
}

package nexusmap

import "math"

// Long-range repulsion for the Nexus layout: an exact O(n^2) sum and a
// Barnes-Hut approximation over a quadtree. The force vectors are added to the
// fx / fy arrays given by the caller.

const (
	minCell  = 1e-3
	maxDepth = 32
)

// point is a force vector being accumulated for one node.
type point struct{ x, y float64 }

// cell is one quadtree node. It holds a single node, a bucket of nodes that
// could not be split further, or four kids.
type cell struct {
	x0, y0 float64
	size   float64
	depth  int
	count  int
	cx, cy float64
	single int
	items  []int
	kids   []*cell
}

func makeCell(x0, y0, size float64, depth int) *cell {
	return &cell{x0: x0, y0: y0, size: size, depth: depth, single: -1}
}

func splittable(c *cell) bool {
	return c.size >= minCell && c.depth < maxDepth
}

func split(c *cell) {
	half := c.size * 0.5
	kids := make([]*cell, 4)
	for k := 0; k < 4; k++ {
		kx, ky := 0.0, 0.0
		if k&1 != 0 {
			kx = half
		}
		if k&2 != 0 {
			ky = half
		}
		kids[k] = makeCell(c.x0+kx, c.y0+ky, half, c.depth+1)
	}
	c.kids = kids
}

func kidOf(c *cell, x, y float64) *cell {
	half := c.size * 0.5
	k := 0
	if x >= c.x0+half {
		k |= 1
	}
	if y >= c.y0+half {
		k |= 2
	}
	return c.kids[k]
}

func inside(c *cell, x, y float64) bool {
	return x >= c.x0 && x <= c.x0+c.size && y >= c.y0 && y <= c.y0+c.size
}

// place inserts node idx, subdividing down from c. A cell keeps at most one
// node unless it cannot be split any more, in which case it holds a bucket.
func place(c *cell, xs, ys []float64, idx int) {
	for {
		if c.items != nil {
			c.items = append(c.items, idx)
			return
		}
		if c.kids != nil {
			c = kidOf(c, xs[idx], ys[idx])
			continue
		}
		if c.single < 0 {
			c.single = idx
			return
		}
		if !splittable(c) {
			c.items = []int{c.single, idx}
			c.single = -1
			return
		}
		prev := c.single
		c.single = -1
		split(c)
		place(kidOf(c, xs[prev], ys[prev]), xs, ys, prev)
	}
}

// aggregate fills in count and centre of mass for every cell.
func aggregate(c *cell, xs, ys []float64) {
	if c.items != nil {
		sx, sy := 0.0, 0.0
		for _, m := range c.items {
			sx += xs[m]
			sy += ys[m]
		}
		c.count = len(c.items)
		c.cx = sx / float64(c.count)
		c.cy = sy / float64(c.count)
		return
	}
	if c.single >= 0 {
		c.count = 1
		c.cx = xs[c.single]
		c.cy = ys[c.single]
		return
	}
	sx, sy, n := 0.0, 0.0, 0
	if c.kids != nil {
		for _, kid := range c.kids {
			aggregate(kid, xs, ys)
			sx += kid.cx * float64(kid.count)
			sy += kid.cy * float64(kid.count)
			n += kid.count
		}
	}
	c.count = n
	if n != 0 {
		c.cx = sx / float64(n)
		c.cy = sy / float64(n)
	} else {
		c.cx = 0
		c.cy = 0
	}
}

func pair(acc *point, strength, dx, dy, d2 float64, iLess bool) {
	if d2 < 1 {
		d2 = 1
		if dx == 0 && dy == 0 {
			if iLess {
				dx = -1
			} else {
				dx = 1
			}
			dy = 0
		}
	}
	acc.x += (strength * dx) / d2
	acc.y += (strength * dy) / d2
}

func bulk(acc *point, weight, dx, dy, d2 float64, i int) {
	if d2 < 1 {
		d2 = 1
		if dx == 0 && dy == 0 {
			if i&1 != 0 {
				dx = -1
			} else {
				dx = 1
			}
			dy = 0
		}
	}
	acc.x += (weight * dx) / d2
	acc.y += (weight * dy) / d2
}

func visit(c *cell, i int, xi, yi, strength, theta2 float64, xs, ys []float64, acc *point) {
	if c.count == 0 {
		return
	}
	if c.kids != nil {
		if !inside(c, xi, yi) {
			dx := xi - c.cx
			dy := yi - c.cy
			d2 := dx*dx + dy*dy
			if c.size*c.size < theta2*d2 {
				bulk(acc, strength*float64(c.count), dx, dy, d2, i)
				return
			}
		}
		for _, kid := range c.kids {
			visit(kid, i, xi, yi, strength, theta2, xs, ys, acc)
		}
		return
	}
	if c.items != nil {
		for _, j := range c.items {
			if j == i {
				continue
			}
			dx := xi - xs[j]
			dy := yi - ys[j]
			pair(acc, strength, dx, dy, dx*dx+dy*dy, i < j)
		}
		return
	}
	j := c.single
	if j < 0 || j == i {
		return
	}
	dx := xi - xs[j]
	dy := yi - ys[j]
	pair(acc, strength, dx, dy, dx*dx+dy*dy, i < j)
}

// RepelExact adds every ordered pair's push straight into fx / fy. O(n^2).
func RepelExact(nodes []Node, strength float64, fx, fy []float64) {
	n := len(nodes)
	for i := 0; i < n; i++ {
		xi := nodes[i].X
		yi := nodes[i].Y
		ax, ay := 0.0, 0.0
		for j := 0; j < n; j++ {
			if j == i {
				continue
			}
			dx := xi - nodes[j].X
			dy := yi - nodes[j].Y
			d2 := dx*dx + dy*dy
			if d2 < 1 {
				d2 = 1
				if dx == 0 && dy == 0 {
					if i < j {
						dx = -1
					} else {
						dx = 1
					}
					dy = 0
				}
			}
			ax += (strength * dx) / d2
			ay += (strength * dy) / d2
		}
		fx[i] += ax
		fy[i] += ay
	}
}

// RepelQuad is the Barnes-Hut approximation: far cells act as one point of
// their total weight. A fixed node pushes but gets no force: it does not move.
func RepelQuad(nodes []Node, strength, theta float64, fx, fy []float64) {
	n := len(nodes)
	if n == 0 {
		return
	}

	xs := make([]float64, n)
	ys := make([]float64, n)
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for i := 0; i < n; i++ {
		x := nodes[i].X
		y := nodes[i].Y
		xs[i] = x
		ys[i] = y
		if x < minX {
			minX = x
		}
		if x > maxX {
			maxX = x
		}
		if y < minY {
			minY = y
		}
		if y > maxY {
			maxY = y
		}
	}

	root := makeCell(minX, minY, math.Max(maxX-minX, maxY-minY), 0)
	for i := 0; i < n; i++ {
		place(root, xs, ys, i)
	}
	aggregate(root, xs, ys)

	theta2 := theta * theta
	acc := point{}
	for i := 0; i < n; i++ {
		if nodes[i].Fixed {
			continue
		}
		acc.x = 0
		acc.y = 0
		visit(root, i, xs[i], ys[i], strength, theta2, xs, ys, &acc)
		fx[i] += acc.x
		fy[i] += acc.y
	}
}

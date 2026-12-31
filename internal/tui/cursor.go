package tui

// cursor is the selection and scroll position of a list. The list length and
// the number of visible rows are passed in, so it can never go stale.
type cursor struct{ sel, off int }

func clamp(v, lo, hi int) int { return max(lo, min(v, hi)) }

// fit keeps the selection inside the list and inside the visible rows.
func (c *cursor) fit(n, rows int) {
	rows = max(1, rows)
	c.sel = clamp(c.sel, 0, max(0, n-1))
	c.off = clamp(c.off, c.sel-rows+1, c.sel)
	c.off = clamp(c.off, 0, max(0, n-rows))
}

func (c *cursor) move(d, n, rows int) {
	c.sel += d
	c.fit(n, rows)
}

// scroll moves the view and pulls the selection along when it would leave.
func (c *cursor) scroll(d, n, rows int) {
	rows = max(1, rows)
	c.off = clamp(c.off+d, 0, max(0, n-rows))
	c.sel = clamp(c.sel, c.off, c.off+rows-1)
	c.fit(n, rows)
}

// step turns a navigation key into a distance.
func step(key string, n, rows int) (int, bool) {
	switch key {
	case "up", "k":
		return -1, true
	case "down", "j":
		return 1, true
	case "pgup":
		return -max(1, rows), true
	case "pgdown":
		return max(1, rows), true
	case "home":
		return -n, true
	case "end":
		return n, true
	}
	return 0, false
}

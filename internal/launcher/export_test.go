package launcher

import "slices"

// MarkNames lists the drawings of the sheet, and the names the tables refer to.
func MarkNames() (drawn, used []string, err error) {
	c, err := newCatalog()
	if err != nil {
		return nil, nil, err
	}
	for name := range c.marks {
		drawn = append(drawn, name)
	}
	used = append(used, fallbackMark)
	for _, name := range c.known {
		used = append(used, name)
	}
	for _, k := range c.kinds {
		used = append(used, k.mark)
	}
	slices.Sort(used)
	return drawn, slices.Compact(used), nil
}

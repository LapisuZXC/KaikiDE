package lang

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ErrInvalidOrder is returned for an order that cannot be used.
var ErrInvalidOrder = errors.New("invalid language order")

// Order is the user's order of languages, the content of lang.json.
type Order struct {
	Order []string `json:"order"`
}

// ParseOrder reads lang.json.
func ParseOrder(raw []byte) (Order, error) {
	var o Order
	if err := json.Unmarshal(raw, &o); err != nil {
		return Order{}, fmt.Errorf("%w: %w", ErrInvalidOrder, err)
	}
	return o, o.Validate()
}

// Validate checks the form of the ids and not whether they are there: an input
// method is missing whenever fcitx5 is not running.
func (o Order) Validate() error {
	for i, id := range o.Order {
		kind, name, _ := strings.Cut(id, ":")
		if (kind != "xkb" && kind != "im") || strings.TrimSpace(name) == "" {
			return fmt.Errorf("%w: %q is not an id from 'kaiki lang'", ErrInvalidOrder, id)
		}
		if slices.Contains(o.Order[:i], id) {
			return fmt.Errorf("%w: %q is named twice", ErrInvalidOrder, id)
		}
	}
	return nil
}

// Missing returns the ids of the order that the menu does not have now.
func (o Order) Missing(st State) []string {
	return slices.DeleteFunc(slices.Clone(o.Order), func(id string) bool {
		return slices.ContainsFunc(st.Entries, func(e Entry) bool { return e.ID == id })
	})
}

// sort puts the named entries first, in the order's order. The others follow as
// they were, so a new layout shows up without a change to the file.
func (o Order) sort(entries []Entry) {
	rank := func(e Entry) int {
		if i := slices.Index(o.Order, e.ID); i >= 0 {
			return i
		}
		return len(o.Order)
	}
	slices.SortStableFunc(entries, func(a, b Entry) int { return cmp.Compare(rank(a), rank(b)) })
}

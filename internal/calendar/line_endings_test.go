package calendar_test

import (
	"testing"
)

// Only the task's own line may change: a note edited on two systems keeps
// each line ending, and one without a final newline does not get one.
func TestEditsLeaveOtherLineEndingsAlone(t *testing.T) {
	t.Parallel()

	const mixed = "# Day\r\n\n## Schedule\r\n- [ ] one\n- [ ] two\r\n```\npasted\r\n```\nend"
	tests := map[string]struct{ note, toggled, deleted, added string }{
		"mixed endings, no final newline": {
			note:    mixed,
			toggled: "# Day\r\n\n## Schedule\r\n- [x] one\n- [ ] two\r\n```\npasted\r\n```\nend",
			deleted: "# Day\r\n\n## Schedule\r\n- [ ] two\r\n```\npasted\r\n```\nend",
			added:   "# Day\r\n\n## Schedule\r\n- [ ] one\n- [ ] two\r\n```\npasted\r\n```\nend\n- [ ] new",
		},
		"mostly CRLF": {
			note:    "## Schedule\r\n\r\n\n- [ ] one\r\n## Next\r\n",
			toggled: "## Schedule\r\n\r\n\n- [x] one\r\n## Next\r\n",
			deleted: "## Schedule\r\n\r\n\n## Next\r\n",
			added:   "## Schedule\r\n\r\n\n- [ ] one\r\n- [ ] new\r\n## Next\r\n",
		},
		"the task is the last line, without a newline": {
			note:    "## Schedule\n\n\n- [ ] one",
			toggled: "## Schedule\n\n\n- [x] one",
			deleted: "## Schedule\n\n\n",
			added:   "## Schedule\n\n\n- [ ] one\n- [ ] new",
		},
		"no plan section, no final newline": {
			note:    "a\nb\nc\n- [ ] one",
			toggled: "a\nb\nc\n- [x] one",
			deleted: "a\nb\nc\n",
			added:   "a\nb\nc\n- [ ] one\n\n## Schedule\n- [ ] new",
		},
	}
	for name, tt := range tests {
		svc, path := seedStaleNote(t, tt.note)
		if _, err := svc.ToggleItem(staleDay, 3, "- [ ] one"); err != nil {
			t.Errorf("%s: toggle: %v", name, err)
		}
		assertNote(t, path, tt.toggled)

		svc, path = seedStaleNote(t, tt.note)
		if err := svc.DeleteItem(staleDay, 3, "- [ ] one"); err != nil {
			t.Errorf("%s: delete: %v", name, err)
		}
		assertNote(t, path, tt.deleted)

		svc, path = seedStaleNote(t, tt.note)
		if _, err := svc.AddItem(staleDay, "new", ""); err != nil {
			t.Errorf("%s: add: %v", name, err)
		}
		assertNote(t, path, tt.added)
	}
}

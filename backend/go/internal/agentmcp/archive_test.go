package agentmcp

import "testing"

func TestArchiveRejectsLegacyAndInvalidSelections(t *testing.T) {
	tools := []Tool{{Name: "archive_search"}, {Name: "archive_read"}, {Name: "archive_list_kbs"}}
	if SupportsArchive(tools[:2]) || SupportsArchive(tools) {
		t.Fatal("legacy unscoped tools accepted")
	}
	for _, ids := range [][]int{nil, {}, {1, 1}, {1, 3}, {0}} {
		b := ArchiveBinding{IDs: ids}
		if b.Valid([]Library{{ID: 1}, {ID: 2}}) {
			t.Errorf("invalid selection accepted %v", ids)
		}
	}
}

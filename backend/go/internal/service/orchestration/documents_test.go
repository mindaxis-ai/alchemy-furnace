package orchestration

import (
	"strings"
	"testing"
)

func TestRetrieveDocumentsFindsRelevantPassageWithCitation(t *testing.T) {
	docs := []DocumentExcerpt{
		{Title: "Coffee", Text: "Boil filtered water."},
		{Title: "服务手册", Text: strings.Repeat("甲", 750) + "设备质保期限为两年。"},
	}
	hits := RetrieveDocuments("设备质保期限是多少", docs)
	if len(hits) != 1 || hits[0].Source != "D1" || hits[0].Title != "服务手册" ||
		!strings.Contains(hits[0].Text, "两年") {
		t.Fatalf("unexpected results: %#v", hits)
	}
	if got := RetrieveDocuments("please tell", docs); len(got) != 0 {
		t.Fatalf("unrelated excerpts: %#v", got)
	}
}

package agentskill

import "testing"

func TestParseSkill(t *testing.T) {
	got, err := Parse("---\r\nname: summarize\r\ndescription: Summarize a document\r\n---\r\nUse three sentences.\r\n")
	if err != nil || got.Name != "summarize" || got.Instructions != "Use three sentences." || got.Enabled {
		t.Fatalf("skill = %#v, err = %v", got, err)
	}
	if _, err := Parse("---\nname: summarize\n---\n"); err == nil {
		t.Fatal("accepted a skill without a body")
	}
}

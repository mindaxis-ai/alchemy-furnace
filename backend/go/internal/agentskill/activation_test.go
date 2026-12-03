package agentskill

import (
	"strings"
	"testing"
)

func TestSkillPromptIncludesOnlyReferencedTextResources(t *testing.T) {
	pkg := Package{
		Skill: Skill{Name: "brief", Instructions: "Read references/style.md and scripts/run.sh."},
		Files: map[string][]byte{
			"references/style.md":  []byte("Use three bullets."),
			"references/unused.md": []byte("Unused content."),
			"scripts/run.sh":       []byte("Script body."),
		},
	}
	prompt := pkg.Prompt()
	if !strings.Contains(prompt, "Use three bullets.") || strings.Contains(prompt, "Unused content.") || strings.Contains(prompt, "Script body.") {
		t.Fatalf("unexpected prompt: %s", prompt)
	}
}

func TestRequestedSkillRequiresExplicitCommand(t *testing.T) {
	for input, want := range map[string]string{
		"/skill brief Summarize this":   "brief",
		" /skill brief\nSummarize this": "brief",
		"What does /skill brief do?":    "",
		"/skill ../brief":               "",
		"/skill":                        "",
	} {
		if got := RequestedSkill(input); got != want {
			t.Errorf("RequestedSkill(%q) = %q; want %q", input, got, want)
		}
	}
}

func TestMatchSkillUsesWholeNameAndHonorsExplicitChoice(t *testing.T) {
	enabled := []string{"brief", "weekly-brief"}
	for input, want := range map[string]string{
		"Please write a weekly brief":             "weekly-brief",
		"A briefing":                              "",
		"/skill unavailable please write a brief": "",
		"/skill brief do a weekly brief":          "brief",
		"brief or weekly brief or second choice":  "weekly-brief",
	} {
		if got := MatchSkill(input, enabled); got != want {
			t.Errorf("MatchSkill(%q) = %q; want %q", input, got, want)
		}
	}
}

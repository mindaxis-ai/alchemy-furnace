package agentskill

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

const MaxBytes = 32 << 10

type Skill struct {
	Name         string `json:"name" yaml:"name"`
	Description  string `json:"description" yaml:"description"`
	Instructions string `json:"instructions" yaml:"-"`
	Enabled      bool   `json:"enabled" yaml:"-"`
}

var validName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func Parse(raw string) (Skill, error) {
	var skill Skill
	if len(raw) > MaxBytes || !utf8.ValidString(raw) {
		return skill, errors.New("SKILL.md must be UTF-8 and at most 32 KiB")
	}
	raw = strings.ReplaceAll(strings.TrimPrefix(raw, "\uFEFF"), "\r\n", "\n")
	header, ok := strings.CutPrefix(raw, "---\n")
	if !ok {
		return skill, errors.New("SKILL.md must start with YAML front matter")
	}
	fields, instructions, ok := strings.Cut(header, "\n---\n")
	if !ok || yaml.Unmarshal([]byte(fields), &skill) != nil {
		return Skill{}, errors.New("invalid SKILL.md front matter")
	}
	skill.Description = strings.TrimSpace(skill.Description)
	skill.Instructions = strings.TrimSpace(instructions)
	if len(skill.Name) > 64 || !validName.MatchString(skill.Name) ||
		skill.Description == "" || utf8.RuneCountInString(skill.Description) > 1024 || skill.Instructions == "" {
		return Skill{}, errors.New("SKILL.md requires a valid name, description and instructions")
	}
	return skill, nil
}

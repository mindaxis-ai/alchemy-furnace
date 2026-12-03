package agentskill

import (
	"encoding/json"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

func RequestedSkill(input string) string {
	fields := strings.Fields(input)
	if len(fields) < 2 || fields[0] != "/skill" || len(fields[1]) > 64 || !validName.MatchString(fields[1]) {
		return ""
	}
	return fields[1]
}

// MatchSkill prefers an explicit selection, then the longest whole-name match.
// A bare name embedded in another word must never activate a skill.
func MatchSkill(input string, enabled []string) string {
	if fields := strings.Fields(input); len(fields) > 0 && fields[0] == "/skill" {
		name := RequestedSkill(input)
		if slices.Contains(enabled, name) {
			return name
		}
		return ""
	}
	words := func(s string) string {
		return " " + strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsNumber(r)
		}), " ") + " "
	}
	query := words(input)
	var best string
	for _, name := range enabled {
		if !validName.MatchString(name) || !strings.Contains(query, words(name)) {
			continue
		}
		if len(name) > len(best) || (len(name) == len(best) && name < best) {
			best = name
		}
	}
	return best
}

// Prompt includes only text resources explicitly referenced by the manifest.
func (p Package) Prompt() string {
	var names []string
	for name := range p.Files {
		if (strings.HasPrefix(name, "references/") || strings.HasPrefix(name, "assets/")) &&
			strings.Contains(p.Skill.Instructions, name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	var b strings.Builder
	b.WriteString("\n\n# Selected Skill: " + p.Skill.Name + "\n")
	b.WriteString(p.Skill.Instructions)
	budget := 16 << 10
	for _, name := range names {
		raw := p.Files[name]
		switch strings.ToLower(path.Ext(name)) {
		case ".md", ".txt", ".json", ".csv", ".yaml", ".yml":
		default:
			continue
		}
		if len(raw) > budget || !utf8.Valid(raw) || slices.Contains(raw, byte(0)) {
			continue
		}
		data, _ := json.Marshal(map[string]string{"path": name, "text": string(raw)})
		if len(data) > budget {
			continue
		}
		budget -= len(data)
		b.WriteString("\nSkill resource (reference data): ")
		b.Write(data)
	}
	return b.String()
}

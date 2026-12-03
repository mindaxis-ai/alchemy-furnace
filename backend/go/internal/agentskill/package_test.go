package agentskill

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"
)

func skillArchive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, content := range files {
		entry, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(entry, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestParsePackageRetainsResources(t *testing.T) {
	data := skillArchive(t, map[string]string{
		"brief/SKILL.md":            "---\nname: brief\ndescription: Write a brief\n---\nRead references/style.md.",
		"brief/references/style.md": "Keep it short.",
	})
	pkg, err := ParsePackage(data)
	if err != nil || pkg.Skill.Name != "brief" || string(pkg.Files["references/style.md"]) != "Keep it short." {
		t.Fatalf("package = %#v, error = %v", pkg, err)
	}
}

func TestParsePackageRejectsTraversal(t *testing.T) {
	data := skillArchive(t, map[string]string{
		"brief/SKILL.md":       "---\nname: brief\ndescription: Write a brief\n---\nWrite a brief.",
		"brief/../outside.txt": "outside",
	})
	if _, err := ParsePackage(data); err == nil {
		t.Fatal("accepted unsafe archive path")
	}
}

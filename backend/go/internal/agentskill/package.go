package agentskill

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"path"
	"strings"
)

const MaxPackageBytes = 8 << 20
const maxPackageEntries = 256

// Package retains resources as data without extracting or executing files.
type Package struct {
	Skill Skill
	Files map[string][]byte
}

func ParsePackage(data []byte) (Package, error) {
	if len(data) > MaxPackageBytes {
		return Package{}, errors.New("skill ZIP exceeds 8 MiB")
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(archive.File) > maxPackageEntries {
		return Package{}, errors.New("invalid skill ZIP or too many entries")
	}
	var manifest *zip.File
	for _, file := range archive.File {
		name := strings.TrimSuffix(file.Name, "/")
		if name == "." || !fs.ValidPath(name) || strings.ContainsAny(name, "\\:\x00") {
			return Package{}, errors.New("unsafe skill ZIP path")
		}
		if file.FileInfo().IsDir() {
			continue
		}
		if !file.Mode().IsRegular() {
			return Package{}, errors.New("skill ZIP contains a special file")
		}
		if path.Base(name) == "SKILL.md" {
			if manifest != nil {
				return Package{}, errors.New("skill ZIP must contain exactly one SKILL.md")
			}
			manifest = file
		}
	}
	if manifest == nil {
		return Package{}, errors.New("skill ZIP is missing SKILL.md")
	}
	body, err := readPackageEntry(manifest, MaxBytes)
	if err != nil {
		return Package{}, err
	}
	skill, err := Parse(string(body))
	if err != nil {
		return Package{}, err
	}
	root := path.Dir(manifest.Name)
	pkg := Package{Skill: skill, Files: make(map[string][]byte)}
	remaining := MaxPackageBytes - len(body)
	for _, file := range archive.File {
		if file == manifest || file.FileInfo().IsDir() {
			continue
		}
		name := file.Name
		if root != "." {
			var inRoot bool
			name, inRoot = strings.CutPrefix(name, root+"/")
			if !inRoot {
				return Package{}, errors.New("skill ZIP contains a file outside the skill directory")
			}
		}
		if _, exists := pkg.Files[name]; exists {
			return Package{}, errors.New("skill ZIP contains duplicate resources")
		}
		raw, err := readPackageEntry(file, remaining)
		if err != nil {
			return Package{}, err
		}
		remaining -= len(raw)
		pkg.Files[name] = raw
	}
	return pkg, nil
}

func readPackageEntry(file *zip.File, limit int) ([]byte, error) {
	if file.UncompressedSize64 > uint64(limit) {
		return nil, errors.New("skill ZIP exceeds the uncompressed size limit")
	}
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, int64(limit)+1))
	if err != nil || len(data) > limit {
		return nil, errors.New("could not read skill ZIP entry within its size limit")
	}
	return data, nil
}

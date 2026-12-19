package agentmcp

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"regexp"
	"slices"
)

type Library struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}
type ArchiveBinding struct {
	Endpoint string `json:"endpoint"`
	IDs      []int  `json:"kb_ids"`
}

var archivePath = regexp.MustCompile("^/mcp(/[1-9][0-9]*)?$")

func ArchiveLibraries(ctx context.Context, endpoint string) ([]Library, error) {
	u, err := url.Parse(endpoint)
	if err != nil || !net.ParseIP(u.Hostname()).IsLoopback() || !archivePath.MatchString(u.Path) || ValidateEndpoint(endpoint) != nil {
		return nil, errors.New("invalid local archive endpoint")
	}
	catalog, err := Discover(ctx, endpoint, "")
	if err != nil || !SupportsArchive(catalog) {
		return nil, errors.New("archive scope unavailable")
	}
	raw, err := Call(ctx, endpoint, "", "archive_list_kbs", map[string]any{})
	if err != nil {
		return nil, err
	}
	var out struct {
		Libraries []Library `json:"libraries"`
	}
	if json.Unmarshal([]byte(raw), &out) != nil || out.Libraries == nil {
		return nil, errors.New("invalid archive catalog")
	}
	return out.Libraries, nil
}
func (b *ArchiveBinding) Valid(libs []Library) bool {
	if b == nil || len(b.IDs) == 0 || len(b.IDs) > 128 {
		return false
	}
	for i, id := range b.IDs {
		if id <= 0 || slices.Contains(b.IDs[:i], id) || !slices.ContainsFunc(libs, func(l Library) bool { return id == l.ID }) {
			return false
		}
	}
	return true
}

// Reject legacy tools which may silently ignore a requested scope.
func SupportsArchive(tools []Tool) bool {
	for _, name := range []string{"archive_list_kbs", "archive_search", "archive_read"} {
		i := slices.IndexFunc(tools, func(t Tool) bool { return t.Name == name })
		if i < 0 {
			return false
		}
		if name == "archive_list_kbs" {
			continue
		}
		var schema struct {
			Properties map[string]struct {
				Type string `json:"type"`
			} `json:"properties"`
		}
		data, err := json.Marshal(tools[i].InputSchema)
		if err != nil || json.Unmarshal(data, &schema) != nil || schema.Properties["kb_ids"].Type != "array" {
			return false
		}
	}
	return true
}

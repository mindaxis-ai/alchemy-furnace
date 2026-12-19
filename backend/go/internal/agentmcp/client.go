package agentmcp

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type Config struct {
	KBIDs          []int    `json:"kb_ids,omitempty"`
	Endpoint       string   `json:"endpoint"`
	EncryptedToken string   `json:"encrypted_token,omitempty"`
	AllowedTools   []string `json:"allowed_tools"`
}

type Tool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	InputSchema any    `json:"input_schema"`
}

func ValidateEndpoint(endpoint string) error {
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" {
		return errors.New("invalid MCP URL")
	}
	if u.Scheme == "https" {
		return nil
	}
	if ip := net.ParseIP(u.Hostname()); u.Scheme == "http" && ip != nil && ip.IsLoopback() {
		return nil
	}
	return errors.New("MCP URL must use HTTPS or a loopback IP")
}

type authTransport struct {
	base  http.RoundTripper
	token string
}

func (t authTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	if t.token != "" {
		req.Header.Set("Authorization", "Bearer "+t.token)
	}
	resp, err := t.base.RoundTrip(req)
	if resp != nil {
		resp.Body = http.MaxBytesReader(nil, resp.Body, 2<<20)
	}
	return resp, err
}

func connect(ctx context.Context, endpoint, token string) (*mcp.ClientSession, error) {
	if err := ValidateEndpoint(endpoint); err != nil {
		return nil, err
	}
	if len(token) > 8192 || strings.ContainsAny(token, "\r\n") {
		return nil, errors.New("invalid MCP token")
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "alchemy-furnace", Version: "1"}, nil)
	httpClient := &http.Client{
		Timeout:       15 * time.Second,
		Transport:     authTransport{base: http.DefaultTransport, token: token},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: endpoint, HTTPClient: httpClient, DisableStandaloneSSE: true, MaxRetries: -1,
	}, nil)
}

func Discover(ctx context.Context, endpoint, token string) ([]Tool, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	session, err := connect(ctx, endpoint, token)
	if err != nil {
		return nil, err
	}
	defer session.Close()
	tools := make([]Tool, 0)
	seen := make(map[string]bool)
	for page, err := range session.Tools(ctx, nil) {
		if err != nil {
			return nil, err
		}
		if page == nil || len(tools) >= 100 || seen[page.Name] {
			return nil, errors.New("invalid or too large MCP tool catalog")
		}
		seen[page.Name] = true
		tools = append(tools, Tool{page.Name, page.Description, page.InputSchema})
	}
	return tools, nil
}

func Call(ctx context.Context, endpoint, token, name string, args map[string]any) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	session, err := connect(ctx, endpoint, token)
	if err != nil {
		return "", err
	}
	defer session.Close()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return "", err
	}
	if result == nil || result.IsError || result.NeedsInput() {
		return "", errors.New("MCP tool failed or requested additional input")
	}
	var lines []string
	for _, item := range result.Content {
		if item, ok := item.(*mcp.TextContent); ok {
			lines = append(lines, item.Text)
		}
	}
	output := strings.Join(lines, "\n")
	if result.StructuredContent != nil {
		data, err := json.Marshal(result.StructuredContent)
		if err != nil {
			return "", err
		}
		output = string(data)
	}
	if strings.TrimSpace(output) == "" || len(output) > 32<<10 {
		return "", errors.New("MCP tool response must contain at most 32 KiB of text")
	}
	return output, nil
}

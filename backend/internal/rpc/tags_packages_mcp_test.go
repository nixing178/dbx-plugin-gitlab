package rpc

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// newTagsPackagesServer 覆盖标签、发布与包仓库的读写端点。
func newTagsPackagesServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/v4/user":
			_, _ = w.Write([]byte(`{"id":7,"username":"demo","name":"Demo User"}`))
		case r.URL.Path == "/api/v4/version":
			_, _ = w.Write([]byte(`{"version":"17.5.5"}`))
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/repository/tags"):
			_, _ = w.Write([]byte(`[{"name":"v1.0.0","message":"release","protected":false,"target":"abc","commit":{"id":"abc","short_id":"abc","title":"init"}}]`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/repository/tags"):
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"name":"v1.0.1","message":"","protected":false,"target":"abc"}`))
		case r.Method == http.MethodDelete && strings.Contains(r.URL.Path, "/repository/tags/"):
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/releases"):
			_, _ = w.Write([]byte(`[{"tag_name":"v1.0.0","name":"v1.0.0","description":"notes"}]`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/releases"):
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"tag_name":"v1.0.0","name":"v1.0.0","description":"notes"}`))
		case r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/releases/"):
			_, _ = w.Write([]byte(`{"tag_name":"v1.0.0","name":"renamed","description":"notes"}`))
		case r.Method == http.MethodDelete && strings.Contains(r.URL.Path, "/releases/"):
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/packages"):
			_, _ = w.Write([]byte(`[{"id":2,"name":"@scope/pkg","version":"1.0.0","package_type":"npm","status":"default","tags":[{"id":1,"name":"latest"}]}]`))
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/package_files"):
			_, _ = w.Write([]byte(`[{"id":5,"package_id":2,"file_name":"pkg-1.0.0.tgz","size":1024}]`))
		case r.Method == http.MethodDelete && strings.Contains(r.URL.Path, "/packages/"):
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"404 Not Found"}`))
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func connectTagsPackages(t *testing.T, service *Service, readOnly bool) {
	t.Helper()
	server := newTagsPackagesServer(t)
	if _, rpcErr := service.Handle(
		context.Background(),
		"connection/connect",
		connectionPayload(t, server, readOnly),
	); rpcErr != nil {
		t.Fatalf("connection/connect: %v", rpcErr)
	}
}

func callMCP(t *testing.T, service *Service, tool string, arguments map[string]any) *MCPCallResult {
	t.Helper()
	params, err := json.Marshal(map[string]any{
		"connectionId": "c1",
		"tool":         tool,
		"arguments":    arguments,
	})
	if err != nil {
		t.Fatalf("marshal params: %v", err)
	}
	result, rpcErr := service.Handle(context.Background(), "mcp/call", params)
	if rpcErr != nil {
		t.Fatalf("mcp/call %s: %v", tool, rpcErr)
	}
	callResult, ok := result.(*MCPCallResult)
	if !ok {
		t.Fatalf("unexpected result type %T", result)
	}
	return callResult
}

func TestMCPTagAndReleaseToolsListed(t *testing.T) {
	service := NewService()
	connectTagsPackages(t, service, false)

	result, rpcErr := service.Handle(context.Background(), "mcp/tools", json.RawMessage(`{"connectionId":"c1"}`))
	if rpcErr != nil {
		t.Fatalf("mcp/tools: %v", rpcErr)
	}
	list, ok := result.(MCPToolList)
	if !ok {
		t.Fatalf("unexpected result type %T", result)
	}
	names := map[string]bool{}
	for _, tool := range list.Tools {
		names[tool.Name] = true
	}
	for _, want := range []string{
		"gitlab_list_tags",
		"gitlab_create_tag",
		"gitlab_delete_tag",
		"gitlab_list_releases",
		"gitlab_create_release",
		"gitlab_update_release",
		"gitlab_delete_release",
		"gitlab_list_packages",
		"gitlab_get_package_files",
		"gitlab_delete_package",
	} {
		if !names[want] {
			t.Fatalf("missing tool %q", want)
		}
	}
}

func TestMCPTagAndPackageToolsHiddenInReadOnly(t *testing.T) {
	service := NewService()
	connectTagsPackages(t, service, true)

	result, rpcErr := service.Handle(context.Background(), "mcp/tools", json.RawMessage(`{"connectionId":"c1"}`))
	if rpcErr != nil {
		t.Fatalf("mcp/tools: %v", rpcErr)
	}
	list, ok := result.(MCPToolList)
	if !ok {
		t.Fatalf("unexpected result type %T", result)
	}
	names := map[string]bool{}
	for _, tool := range list.Tools {
		names[tool.Name] = true
	}
	// 只读工具仍然暴露
	for _, want := range []string{"gitlab_list_tags", "gitlab_list_releases", "gitlab_list_packages"} {
		if !names[want] {
			t.Fatalf("read tool %q must stay visible in read-only mode", want)
		}
	}
	// 写工具必须隐藏
	for _, hidden := range []string{
		"gitlab_create_tag",
		"gitlab_delete_tag",
		"gitlab_create_release",
		"gitlab_update_release",
		"gitlab_delete_release",
		"gitlab_delete_package",
	} {
		if names[hidden] {
			t.Fatalf("write tool %q must be hidden in read-only mode", hidden)
		}
	}
}

func TestMCPListTagsAndReleases(t *testing.T) {
	service := NewService()
	connectTagsPackages(t, service, true)

	tags := callMCP(t, service, "gitlab_list_tags", map[string]any{"projectId": "demo/app"})
	if tags.IsError {
		t.Fatalf("list_tags error: %+v", tags.Content)
	}
	if !strings.Contains(tags.Content[0].Text, "v1.0.0") {
		t.Fatalf("tags content = %s", tags.Content[0].Text)
	}

	releases := callMCP(t, service, "gitlab_list_releases", map[string]any{"projectId": "demo/app"})
	if releases.IsError {
		t.Fatalf("list_releases error: %+v", releases.Content)
	}
	if !strings.Contains(releases.Content[0].Text, "notes") {
		t.Fatalf("releases content = %s", releases.Content[0].Text)
	}
}

func TestMCPListPackagesAndFiles(t *testing.T) {
	service := NewService()
	connectTagsPackages(t, service, true)

	packages := callMCP(t, service, "gitlab_list_packages", map[string]any{
		"projectId":   "demo/app",
		"packageType": "npm",
	})
	if packages.IsError {
		t.Fatalf("list_packages error: %+v", packages.Content)
	}
	if !strings.Contains(packages.Content[0].Text, "@scope/pkg") {
		t.Fatalf("packages content = %s", packages.Content[0].Text)
	}

	files := callMCP(t, service, "gitlab_get_package_files", map[string]any{
		"projectId": "demo/app",
		"packageId": 2,
	})
	if files.IsError {
		t.Fatalf("get_package_files error: %+v", files.Content)
	}
	if !strings.Contains(files.Content[0].Text, "pkg-1.0.0.tgz") {
		t.Fatalf("files content = %s", files.Content[0].Text)
	}
}

func TestMCPTagAndReleaseWrites(t *testing.T) {
	service := NewService()
	connectTagsPackages(t, service, false)

	created := callMCP(t, service, "gitlab_create_tag", map[string]any{
		"projectId": "demo/app",
		"tagName":   "v1.0.1",
		"ref":       "main",
	})
	if created.IsError {
		t.Fatalf("create_tag error: %+v", created.Content)
	}
	if !strings.Contains(created.Content[0].Text, "v1.0.1") {
		t.Fatalf("create_tag content = %s", created.Content[0].Text)
	}

	deleted := callMCP(t, service, "gitlab_delete_tag", map[string]any{
		"projectId": "demo/app",
		"tagName":   "v1.0.1",
	})
	if deleted.IsError {
		t.Fatalf("delete_tag error: %+v", deleted.Content)
	}

	release := callMCP(t, service, "gitlab_create_release", map[string]any{
		"projectId":   "demo/app",
		"tagName":     "v1.0.0",
		"title":       "v1.0.0",
		"description": "notes",
	})
	if release.IsError {
		t.Fatalf("create_release error: %+v", release.Content)
	}

	updated := callMCP(t, service, "gitlab_update_release", map[string]any{
		"projectId": "demo/app",
		"tagName":   "v1.0.0",
		"title":     "renamed",
	})
	if updated.IsError {
		t.Fatalf("update_release error: %+v", updated.Content)
	}
	if !strings.Contains(updated.Content[0].Text, "renamed") {
		t.Fatalf("update_release content = %s", updated.Content[0].Text)
	}

	removed := callMCP(t, service, "gitlab_delete_release", map[string]any{
		"projectId": "demo/app",
		"tagName":   "v1.0.0",
	})
	if removed.IsError {
		t.Fatalf("delete_release error: %+v", removed.Content)
	}
}

func TestMCPUpdateReleaseRequiresAField(t *testing.T) {
	service := NewService()
	connectTagsPackages(t, service, false)

	result := callMCP(t, service, "gitlab_update_release", map[string]any{
		"projectId": "demo/app",
		"tagName":   "v1.0.0",
	})
	if !result.IsError {
		t.Fatalf("expected an error when no field is provided")
	}
}

func TestMCPDeletePackageBlockedInReadOnly(t *testing.T) {
	service := NewService()
	connectTagsPackages(t, service, true)

	result := callMCP(t, service, "gitlab_delete_package", map[string]any{
		"projectId": "demo/app",
		"packageId": 2,
	})
	if !result.IsError {
		t.Fatalf("expected read_only error, got %+v", result.Content)
	}
	if !strings.Contains(result.Content[0].Text, "read_only") {
		t.Fatalf("error text = %s", result.Content[0].Text)
	}
}

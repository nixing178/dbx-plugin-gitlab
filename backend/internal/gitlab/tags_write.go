package gitlab

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Tag 是 GitLab 仓库标签。
type Tag struct {
	Name    string `json:"name"`
	Message string `json:"message,omitempty"`
	Target  string `json:"target,omitempty"`
	Commit  struct {
		ID            string    `json:"id"`
		ShortID       string    `json:"short_id"`
		CommittedDate time.Time `json:"committed_date"`
	} `json:"commit"`
}

// TagPage 是标签分页结果。
type TagPage struct {
	Items   []Tag `json:"items"`
	Page    int   `json:"page"`
	HasMore bool  `json:"has_more"`
}

// Tags 列出仓库标签。
func (c *Client) Tags(
	ctx context.Context,
	projectID, search string,
	page, perPage int,
) (*TagPage, error) {
	base, err := projectPath(projectID)
	if err != nil {
		return nil, err
	}

	query := pagingQuery(page, perPage)
	if trimmed := strings.TrimSpace(search); trimmed != "" {
		query.Set("search", trimmed)
	}

	var items []Tag
	header, err := c.getJSON(ctx, base+"/repository/tags", query, &items)
	if err != nil {
		return nil, err
	}
	current, hasMore, _ := pageFromHeader(header)
	return &TagPage{Items: ensureSlice(items), Page: current, HasMore: hasMore}, nil
}

// CreateTag 从现有分支、标签或提交 SHA 创建标签。
// GitLab 对非法标签名/已存在标签返回 400，错误信息原样交给 UI 展示。
func (c *Client) CreateTag(
	ctx context.Context,
	projectID, name, ref, message string,
) (*Tag, error) {
	base, err := projectPath(projectID)
	if err != nil {
		return nil, err
	}

	tagName := strings.TrimSpace(name)
	start := strings.TrimSpace(ref)
	if tagName == "" {
		return nil, invalidConfig("tag name is required")
	}
	if start == "" {
		return nil, invalidConfig("ref is required")
	}

	payload := map[string]any{"tag_name": tagName, "ref": start}
	if msg := strings.TrimSpace(message); msg != "" {
		payload["message"] = msg
	}

	var created Tag
	if _, err := c.writeJSON(
		ctx,
		http.MethodPost,
		base+"/repository/tags",
		nil,
		payload,
		&created,
	); err != nil {
		return nil, err
	}
	return &created, nil
}

// DeleteTag 删除仓库标签。
// 保护标签 / 无权限时 GitLab 返回 4xx，错误原样抛出，由 UI 展示。
func (c *Client) DeleteTag(ctx context.Context, projectID, tag string) error {
	base, err := projectPath(projectID)
	if err != nil {
		return err
	}

	name := strings.TrimSpace(tag)
	if name == "" {
		return invalidConfig("tag name is required")
	}

	_, err = c.writeJSON(
		ctx,
		http.MethodDelete,
		base+"/repository/tags/"+url.PathEscape(name),
		nil,
		nil,
		nil,
	)
	return err
}

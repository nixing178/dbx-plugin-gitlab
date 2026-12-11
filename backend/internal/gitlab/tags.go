package gitlab

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Tag 是仓库标签。message 是附注标签的说明，轻量标签为空。
type Tag struct {
	Name      string   `json:"name"`
	Message   string   `json:"message"`
	Protected bool     `json:"protected"`
	Target    string   `json:"target"`
	Commit    *Commit  `json:"commit,omitempty"`
	Release   *Release `json:"release,omitempty"`
}

// Release 是标签关联的发布；未创建发布时 GitLab 返回 null。
type Release struct {
	TagName     string  `json:"tag_name"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	CreatedAt   string  `json:"created_at"`
	ReleasedAt  string  `json:"released_at"`
	Upcoming    bool    `json:"upcoming_release"`
	Commit      *Commit `json:"commit,omitempty"`
	Author      *User   `json:"author,omitempty"`
}

// ReleasePage 是发布分页结果。
type ReleasePage struct {
	Items   []Release `json:"items"`
	Page    int       `json:"page"`
	HasMore bool      `json:"has_more"`
	Total   int       `json:"total"`
}

// ReleaseOptions 是发布列表的筛选与排序条件。
type ReleaseOptions struct {
	Search  string
	OrderBy string
	Sort    string
	Page    int
	PerPage int
}

// Releases 列出项目发布。GitLab 默认按发布日期倒序。
func (c *Client) Releases(
	ctx context.Context,
	projectID string,
	opts ReleaseOptions,
) (*ReleasePage, error) {
	base, err := projectPath(projectID)
	if err != nil {
		return nil, err
	}

	query := pagingQuery(opts.Page, opts.PerPage)
	if trimmed := strings.TrimSpace(opts.Search); trimmed != "" {
		query.Set("search", trimmed)
	}
	orderBy := strings.TrimSpace(opts.OrderBy)
	if orderBy == "" {
		orderBy = "released_at"
	}
	query.Set("order_by", orderBy)
	sortOrder := strings.ToLower(strings.TrimSpace(opts.Sort))
	if sortOrder != "asc" && sortOrder != "desc" {
		sortOrder = "desc"
	}
	query.Set("sort", sortOrder)

	var items []Release
	header, err := c.getJSON(ctx, base+"/releases", query, &items)
	if err != nil {
		return nil, err
	}
	current, hasMore, total := pageFromHeader(header)
	return &ReleasePage{Items: ensureSlice(items), Page: current, HasMore: hasMore, Total: total}, nil
}

// DeleteRelease 删除发布（标签本身保留）。
func (c *Client) DeleteRelease(ctx context.Context, projectID, tagName string) error {
	base, err := projectPath(projectID)
	if err != nil {
		return err
	}
	trimmed := strings.TrimSpace(tagName)
	if trimmed == "" {
		return invalidConfig("tag name is required")
	}

	_, err = c.writeJSON(
		ctx,
		http.MethodDelete,
		base+"/releases/"+url.PathEscape(trimmed),
		nil,
		nil,
		nil,
	)
	return err
}

// UpdateReleaseInput 是编辑发布的字段；nil 表示不修改。
type UpdateReleaseInput struct {
	Name        *string
	Description *string
}

// UpdateRelease 编辑已有发布。
func (c *Client) UpdateRelease(
	ctx context.Context,
	projectID, tagName string,
	input UpdateReleaseInput,
) (*Release, error) {
	base, err := projectPath(projectID)
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(tagName)
	if trimmed == "" {
		return nil, invalidConfig("tag name is required")
	}

	payload := map[string]any{}
	if input.Name != nil {
		payload["name"] = strings.TrimSpace(*input.Name)
	}
	if input.Description != nil {
		payload["description"] = *input.Description
	}
	if len(payload) == 0 {
		return nil, invalidConfig("no fields to update")
	}

	var release Release
	if _, err := c.writeJSON(
		ctx,
		http.MethodPut,
		base+"/releases/"+url.PathEscape(trimmed),
		nil,
		payload,
		&release,
	); err != nil {
		return nil, err
	}
	return &release, nil
}

// CreateReleaseInput 是新建发布的字段。
type TagPage struct {
	Items   []Tag `json:"items"`
	Page    int   `json:"page"`
	HasMore bool  `json:"has_more"`
	Total   int   `json:"total"`
}

// TagOptions 是标签列表的筛选与排序条件。
type TagOptions struct {
	Search  string
	OrderBy string
	Sort    string
	Page    int
	PerPage int
}

// Tags 列出仓库标签。GitLab 默认按更新时间倒序，与网页标签页一致。
func (c *Client) Tags(ctx context.Context, projectID string, opts TagOptions) (*TagPage, error) {
	base, err := projectPath(projectID)
	if err != nil {
		return nil, err
	}

	query := pagingQuery(opts.Page, opts.PerPage)
	if trimmed := strings.TrimSpace(opts.Search); trimmed != "" {
		query.Set("search", trimmed)
	}
	orderBy := strings.TrimSpace(opts.OrderBy)
	if orderBy == "" {
		orderBy = "updated"
	}
	query.Set("order_by", orderBy)
	sortOrder := strings.ToLower(strings.TrimSpace(opts.Sort))
	if sortOrder != "asc" && sortOrder != "desc" {
		sortOrder = "desc"
	}
	query.Set("sort", sortOrder)

	var items []Tag
	header, err := c.getJSON(ctx, base+"/repository/tags", query, &items)
	if err != nil {
		return nil, err
	}
	current, hasMore, total := pageFromHeader(header)
	return &TagPage{Items: ensureSlice(items), Page: current, HasMore: hasMore, Total: total}, nil
}

// CreateTagInput 是新建标签的字段。
// Ref 可以是分支、标签或提交 SHA；Message 非空时创建附注标签。
type CreateTagInput struct {
	Name    string
	Ref     string
	Message string
}

// CreateTag 新建标签。
func (c *Client) CreateTag(ctx context.Context, projectID string, input CreateTagInput) (*Tag, error) {
	base, err := projectPath(projectID)
	if err != nil {
		return nil, err
	}

	name := strings.TrimSpace(input.Name)
	ref := strings.TrimSpace(input.Ref)
	if name == "" {
		return nil, invalidConfig("tag name is required")
	}
	if ref == "" {
		return nil, invalidConfig("ref is required")
	}

	payload := map[string]any{"tag_name": name, "ref": ref}
	if message := strings.TrimSpace(input.Message); message != "" {
		payload["message"] = message
	}

	var tag Tag
	if _, err := c.writeJSON(
		ctx,
		http.MethodPost,
		base+"/repository/tags",
		nil,
		payload,
		&tag,
	); err != nil {
		return nil, err
	}
	return &tag, nil
}

// DeleteTag 删除标签。
func (c *Client) DeleteTag(ctx context.Context, projectID, name string) error {
	base, err := projectPath(projectID)
	if err != nil {
		return err
	}
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return invalidConfig("tag name is required")
	}

	_, err = c.writeJSON(
		ctx,
		http.MethodDelete,
		base+"/repository/tags/"+url.PathEscape(trimmed),
		nil,
		nil,
		nil,
	)
	return err
}

// maxArchiveBytes 限制单次源码包下载。
// 响应要经 base64 塞进 JSON，而 SDK 单条 JSON 上限 8 MiB，
// base64 膨胀约 4/3，所以原始字节压到 5 MiB 以内。
const maxArchiveBytes = 5 << 20

// TagArchive 下载标签的源码压缩包。
// 超过上限时只返回大小，由 UI 提示到 GitLab 网页下载。
func (c *Client) TagArchive(ctx context.Context, projectID, name string) (*ArtifactDownload, error) {
	base, err := projectPath(projectID)
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return nil, invalidConfig("tag name is required")
	}

	if err := c.ensureAuthorized(ctx); err != nil {
		return nil, err
	}

	query := url.Values{}
	query.Set("sha", trimmed)
	endpoint := c.baseURL + "/api/v4" + base + "/repository/archive.zip?" + query.Encode()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, invalidConfig("cannot build request: %v", err)
	}
	c.applyAuth(request)
	request.Header.Set("User-Agent", userAgent)

	response, err := c.http.Do(request)
	if err != nil {
		return nil, &APIError{Kind: ErrNetwork, Message: err.Error()}
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		payload, _ := io.ReadAll(io.LimitReader(response.Body, maxErrorBody))
		return nil, mapHTTPError(response, payload)
	}

	filename := parseContentDispositionFilename(response.Header.Get("Content-Disposition"))
	if filename == "" {
		filename = trimmed + ".zip"
	}

	size, _ := strconv.ParseInt(response.Header.Get("Content-Length"), 10, 64)
	if size > maxArchiveBytes {
		return &ArtifactDownload{Filename: filename, Size: size, TooLarge: true}, nil
	}

	payload, err := io.ReadAll(io.LimitReader(response.Body, maxArchiveBytes+1))
	if err != nil {
		return nil, &APIError{Kind: ErrNetwork, Message: err.Error()}
	}
	if int64(len(payload)) > maxArchiveBytes {
		return &ArtifactDownload{
			Filename: filename,
			Size:     int64(len(payload)),
			TooLarge: true,
		}, nil
	}

	return &ArtifactDownload{
		Filename: filename,
		Size:     int64(len(payload)),
		Encoding: "base64",
		Data:     base64.StdEncoding.EncodeToString(payload),
	}, nil
}

// CreateReleaseInput 是新建发布的字段。
type CreateReleaseInput struct {
	TagName     string
	Title       string
	Description string
}

// CreateRelease 为已有标签创建发布。
// GitLab 要求 tag_name 已存在；name 为空时回退到标签名。
func (c *Client) CreateRelease(
	ctx context.Context,
	projectID string,
	input CreateReleaseInput,
) (*Release, error) {
	base, err := projectPath(projectID)
	if err != nil {
		return nil, err
	}

	tagName := strings.TrimSpace(input.TagName)
	if tagName == "" {
		return nil, invalidConfig("tag name is required")
	}

	payload := map[string]any{"tag_name": tagName}
	if name := strings.TrimSpace(input.Title); name != "" {
		payload["name"] = name
	}
	if description := strings.TrimSpace(input.Description); description != "" {
		payload["description"] = description
	}

	var release Release
	if _, err := c.writeJSON(
		ctx,
		http.MethodPost,
		base+"/releases",
		nil,
		payload,
		&release,
	); err != nil {
		return nil, err
	}
	return &release, nil
}


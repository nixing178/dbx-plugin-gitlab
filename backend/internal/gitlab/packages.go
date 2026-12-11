package gitlab

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// maxPackageFileBytes 限制单次包文件下载。
// 响应要经 base64 塞进 JSON，而 SDK 单条 JSON 上限 8 MiB，
// base64 膨胀约 4/3，所以原始字节压到 5 MiB 以内。
const maxPackageFileBytes = 5 << 20

// PackageTag 是包的标签（例如 npm 的 dist-tag）。
type PackageTag struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// PackageLinks 是包在 GitLab 网页上的链接。
type PackageLinks struct {
	WebPath       string `json:"web_path"`
	DeleteAPIPath string `json:"delete_api_path"`
}

// Package 是包仓库里的一个包版本。
type Package struct {
	ID               int          `json:"id"`
	Name             string       `json:"name"`
	Version          string       `json:"version"`
	PackageType      string       `json:"package_type"`
	Status           string       `json:"status"`
	Links            PackageLinks `json:"_links"`
	CreatedAt        string       `json:"created_at"`
	LastDownloadedAt string       `json:"last_downloaded_at"`
	CreatorID        int          `json:"creator_id"`
	Tags             []PackageTag `json:"tags"`
}

// PackageFile 是包内的一个文件。
type PackageFile struct {
	ID         int    `json:"id"`
	PackageID  int    `json:"package_id"`
	CreatedAt  string `json:"created_at"`
	FileName   string `json:"file_name"`
	Size       int64  `json:"size"`
	FileMD5    string `json:"file_md5"`
	FileSHA1   string `json:"file_sha1"`
	FileSHA256 string `json:"file_sha256"`
}

// PackagePage 是包分页结果。
type PackagePage struct {
	Items   []Package `json:"items"`
	Page    int       `json:"page"`
	HasMore bool      `json:"has_more"`
	Total   int       `json:"total"`
}

// PackageOptions 是包列表的筛选条件。
type PackageOptions struct {
	PackageType string
	PackageName string
	Search      string
	Page        int
	PerPage     int
}

// Packages 列出项目的包。GitLab 默认按创建时间倒序。
func (c *Client) Packages(
	ctx context.Context,
	projectID string,
	opts PackageOptions,
) (*PackagePage, error) {
	base, err := projectPath(projectID)
	if err != nil {
		return nil, err
	}

	query := pagingQuery(opts.Page, opts.PerPage)
	if trimmed := strings.TrimSpace(opts.PackageType); trimmed != "" {
		query.Set("package_type", trimmed)
	}
	if trimmed := strings.TrimSpace(opts.PackageName); trimmed != "" {
		query.Set("package_name", trimmed)
	}
	if trimmed := strings.TrimSpace(opts.Search); trimmed != "" {
		query.Set("search", trimmed)
	}

	var items []Package
	header, err := c.getJSON(ctx, base+"/packages", query, &items)
	if err != nil {
		return nil, err
	}
	current, hasMore, total := pageFromHeader(header)
	for index := range items {
		items[index].Tags = ensureSlice(items[index].Tags)
	}
	return &PackagePage{Items: ensureSlice(items), Page: current, HasMore: hasMore, Total: total}, nil
}

// PackageFiles 列出包内的文件。
func (c *Client) PackageFiles(
	ctx context.Context,
	projectID string,
	packageID int,
) ([]PackageFile, error) {
	base, err := projectPath(projectID)
	if err != nil {
		return nil, err
	}
	if packageID <= 0 {
		return nil, invalidConfig("package id is required")
	}

	var items []PackageFile
	if _, err := c.getJSON(
		ctx,
		base+"/packages/"+strconv.Itoa(packageID)+"/package_files",
		pagingQuery(1, 100),
		&items,
	); err != nil {
		return nil, err
	}
	return ensureSlice(items), nil
}

// DeletePackage 删除一个包版本。
func (c *Client) DeletePackage(ctx context.Context, projectID string, packageID int) error {
	base, err := projectPath(projectID)
	if err != nil {
		return err
	}
	if packageID <= 0 {
		return invalidConfig("package id is required")
	}

	_, err = c.writeJSON(
		ctx,
		http.MethodDelete,
		base+"/packages/"+strconv.Itoa(packageID),
		nil,
		nil,
		nil,
	)
	return err
}

// PackageFileDownload 下载包内的一个文件。
// 超过上限时只返回大小，由 UI 提示到 GitLab 网页下载。
func (c *Client) PackageFileDownload(
	ctx context.Context,
	projectID string,
	packageID, fileID int,
) (*ArtifactDownload, error) {
	base, err := projectPath(projectID)
	if err != nil {
		return nil, err
	}
	if packageID <= 0 {
		return nil, invalidConfig("package id is required")
	}
	if fileID <= 0 {
		return nil, invalidConfig("package file id is required")
	}

	if err := c.ensureAuthorized(ctx); err != nil {
		return nil, err
	}

	endpoint := c.baseURL + "/api/v4" + base + "/packages/" + strconv.Itoa(packageID) +
		"/package_files/" + strconv.Itoa(fileID) + "/download"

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
		filename = "package-" + strconv.Itoa(packageID) + "-" + strconv.Itoa(fileID)
	}

	size, _ := strconv.ParseInt(response.Header.Get("Content-Length"), 10, 64)
	if size > maxPackageFileBytes {
		return &ArtifactDownload{Filename: filename, Size: size, TooLarge: true}, nil
	}

	payload, err := io.ReadAll(io.LimitReader(response.Body, maxPackageFileBytes+1))
	if err != nil {
		return nil, &APIError{Kind: ErrNetwork, Message: err.Error()}
	}
	if int64(len(payload)) > maxPackageFileBytes {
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

// packageWebURL 拼包在 GitLab 网页上的地址。
func packageWebURL(webURL, webPath string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(webURL), "/")
	path := strings.TrimSpace(webPath)
	if trimmed == "" || path == "" {
		return ""
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return trimmed + path
}

// PackageWebURL 是 packageWebURL 的导出包装，供 RPC 层补全网页地址。
func PackageWebURL(webURL, webPath string) string { return packageWebURL(webURL, webPath) }

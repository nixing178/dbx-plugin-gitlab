/**
 * 发布页的展示契约（纯函数）。
 *
 * 排序、筛选、资源链接都放在这里，组件只负责渲染。
 */
import type { TagRelease } from "../types";

export type ReleaseOrderBy = "released_at" | "created_at";

export type ReleaseSortDir = "asc" | "desc";

export const RELEASE_ORDER_BYS: ReleaseOrderBy[] = ["released_at", "created_at"];

export const DEFAULT_RELEASE_ORDER: ReleaseOrderBy = "released_at";

export const DEFAULT_RELEASE_SORT: ReleaseSortDir = "desc";

function isReleaseOrderBy(value?: string): value is ReleaseOrderBy {
  return typeof value === "string" && (RELEASE_ORDER_BYS as string[]).includes(value);
}

/** 排序参数归一化：非法值回退到 GitLab 网页默认（发布日期、降序）。 */
export function releaseSort(
  rawOrderBy?: string,
  rawSort?: string,
): { orderBy: ReleaseOrderBy; sort: ReleaseSortDir } {
  const orderBy = isReleaseOrderBy(rawOrderBy) ? rawOrderBy : DEFAULT_RELEASE_ORDER;
  const sort: ReleaseSortDir = rawSort === "asc" || rawSort === "desc" ? rawSort : DEFAULT_RELEASE_SORT;
  return { orderBy, sort };
}

/** 客户端即时筛选：标签名或发布标题命中即可。 */
export function filterReleases(items: TagRelease[], keyword: string): TagRelease[] {
  const needle = keyword.trim().toLowerCase();
  if (!needle) return items;
  return items.filter(
    (item) =>
      item.tag_name.toLowerCase().includes(needle) ||
      (item.name ?? "").toLowerCase().includes(needle),
  );
}

function trimBase(webUrl: string): string {
  return (webUrl ?? "").replace(/\/+$/, "");
}

/** 发布详情页地址。 */
export function releaseUrl(webUrl: string, tagName: string): string {
  return `${trimBase(webUrl)}/-/releases/${encodeURIComponent(tagName)}`;
}

/** 发布页展示标题：name 为空时回退到标签名。 */
export function releaseTitle(release: TagRelease): string {
  return (release.name ?? "").trim() || release.tag_name;
}

/** 发布时间：优先 released_at，缺失时回退 created_at。 */
export function releaseTime(release: TagRelease): string {
  return release.released_at || release.created_at || "";
}

/** 源码包下载地址（zip）。 */
export function releaseArchiveUrl(webUrl: string, tagName: string): string {
  const encoded = encodeURIComponent(tagName);
  return `${trimBase(webUrl)}/-/archive/${encoded}/${encoded}.zip`;
}

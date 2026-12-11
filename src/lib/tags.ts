/**
 * 标签页的展示契约（纯函数）。
 *
 * 排序、筛选、链接拼装都放在这里，组件只负责渲染，
 * 这样 GitLab 标签页那套「搜索 + 排序 + 行内操作」的规则可被单测覆盖。
 */
import type { Tag } from "../types";

/** GitLab 标签页支持的排序字段。 */
export type TagOrderBy = "updated" | "name" | "version";

export type TagSortDir = "asc" | "desc";

export const TAG_ORDER_BYS: TagOrderBy[] = ["updated", "name", "version"];

export const DEFAULT_TAG_ORDER: TagOrderBy = "updated";

export const DEFAULT_TAG_SORT: TagSortDir = "desc";

function isTagOrderBy(value?: string): value is TagOrderBy {
  return typeof value === "string" && (TAG_ORDER_BYS as string[]).includes(value);
}

/** 排序参数归一化：非法值回退到 GitLab 网页默认（更新时间、降序）。 */
export function tagSort(
  rawOrderBy?: string,
  rawSort?: string,
): { orderBy: TagOrderBy; sort: TagSortDir } {
  const orderBy = isTagOrderBy(rawOrderBy) ? rawOrderBy : DEFAULT_TAG_ORDER;
  const sort: TagSortDir = rawSort === "asc" || rawSort === "desc" ? rawSort : DEFAULT_TAG_SORT;
  return { orderBy, sort };
}

/** 客户端即时筛选：空关键字原样返回，避免每次输入都重建数组。 */
export function filterTags(items: Tag[], keyword: string): Tag[] {
  const needle = keyword.trim().toLowerCase();
  if (!needle) return items;
  return items.filter((item) => item.name.toLowerCase().includes(needle));
}

function trimBase(webUrl: string): string {
  return (webUrl ?? "").replace(/\/+$/, "");
}

/** 标签文件树页；标签名里的 `/`、`#` 必须编码，否则会被当成路径和锚点。 */
export function tagTreeUrl(webUrl: string, name: string): string {
  return `${trimBase(webUrl)}/-/tree/${encodeURIComponent(name)}`;
}

/** 标签源码压缩包下载地址。 */
export function tagArchiveUrl(webUrl: string, name: string): string {
  const encoded = encodeURIComponent(name);
  return `${trimBase(webUrl)}/-/archive/${encoded}/${encoded}.zip`;
}

/** 「创建发布」页面地址，带上标签名。 */
export function tagReleaseUrl(webUrl: string, name: string): string {
  return `${trimBase(webUrl)}/-/releases/new?tag_name=${encodeURIComponent(name)}`;
}

/** 标签的提交短 sha；实例没下发 commit 时退回 target。 */
export function tagShortSha(tag: Tag): string {
  return tag.commit?.short_id || tag.commit?.id?.slice(0, 8) || tag.target?.slice(0, 8) || "";
}

/** 标签说明：只有附注标签才有 message，轻量标签为空。 */
export function tagMessage(tag: Tag): string {
  return (tag.message ?? "").trim();
}

/** 元信息行里的提交标题，与 GitLab 标签页一致。 */
export function tagCommitTitle(tag: Tag): string {
  return (tag.commit?.title ?? "").trim();
}

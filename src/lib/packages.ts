/**
 * 包仓库页的展示契约（纯函数）。
 *
 * 包类型归一化、筛选、安装命令拼装都放在这里，组件只负责渲染。
 */
import type { Package } from "../types";

/** GitLab 支持的包类型；空串表示「全部」。 */
export type PackageType =
  | ""
  | "npm"
  | "maven"
  | "nuget"
  | "pypi"
  | "composer"
  | "conan"
  | "generic"
  | "golang"
  | "helm"
  | "rpm"
  | "debian";

export const PACKAGE_TYPES: PackageType[] = [
  "",
  "npm",
  "maven",
  "nuget",
  "pypi",
  "composer",
  "conan",
  "generic",
  "golang",
  "helm",
  "rpm",
  "debian",
];

/** 包类型徽章文案的 i18n key 后缀；未知类型回退到 generic。 */
export function packageTypeKey(type: string): string {
  const normalized = (type ?? "").trim().toLowerCase();
  return PACKAGE_TYPES.includes(normalized as PackageType) && normalized
    ? `packageType_${normalized}`
    : "packageType_generic";
}

/** 客户端即时筛选：包名或版本命中即可。 */
export function filterPackages(items: Package[], keyword: string): Package[] {
  const needle = keyword.trim().toLowerCase();
  if (!needle) return items;
  return items.filter(
    (item) =>
      item.name.toLowerCase().includes(needle) ||
      (item.version ?? "").toLowerCase().includes(needle),
  );
}

/** 包名去掉 scope 前缀，用于列表主标题（`@jinyi/foo` → `foo`）。 */
export function packageShortName(name: string): string {
  const trimmed = (name ?? "").trim();
  const slash = trimmed.lastIndexOf("/");
  return slash >= 0 ? trimmed.slice(slash + 1) : trimmed;
}

/** 包名里的 scope（`@jinyi/foo` → `@jinyi`），没有则返回空串。 */
export function packageScope(name: string): string {
  const trimmed = (name ?? "").trim();
  if (!trimmed.startsWith("@")) return "";
  const slash = trimmed.indexOf("/");
  return slash > 0 ? trimmed.slice(0, slash) : "";
}

/** 包在 GitLab 网页上的地址。 */
export function packageWebUrl(webUrl: string, webPath: string): string {
  const base = (webUrl ?? "").replace(/\/+$/, "");
  const path = (webPath ?? "").trim();
  if (!base || !path) return "";
  return `${base}${path.startsWith("/") ? path : `/${path}`}`;
}

/** 项目级 npm registry 地址。 */
export function npmRegistryUrl(webUrl: string, projectPath: string): string {
  const base = (webUrl ?? "").replace(/\/+$/, "");
  const path = (projectPath ?? "").trim();
  if (!base || !path) return "";
  return `${base}/api/v4/projects/${encodeURIComponent(path)}/packages/npm/`;
}

/** npm 安装命令；registry 为空时返回空串。 */
export function npmInstallCommand(registry: string, name: string, version: string): string {
  if (!registry || !name) return "";
  const suffix = version ? `@${version}` : "";
  return `npm install ${name}${suffix} --registry=${registry}`;
}

/** `.npmrc` 片段，供用户复制到项目里。 */
export function npmrcSnippet(registry: string, scope: string): string {
  if (!registry) return "";
  const lines = [`registry=${registry}`];
  if (scope) lines.push(`${scope}:registry=${registry}`);
  return lines.join("\n");
}

/** 包文件大小展示；未知返回 "-"。 */
export function packageFileSize(size: number): string {
  if (!Number.isFinite(size) || size <= 0) return "-";
  if (size < 1024) return `${Math.floor(size)} B`;
  const units = ["KB", "MB", "GB"];
  let value = size / 1024;
  let index = 0;
  while (value >= 1024 && index < units.length - 1) {
    value /= 1024;
    index += 1;
  }
  return `${value.toFixed(1)} ${units[index]}`;
}

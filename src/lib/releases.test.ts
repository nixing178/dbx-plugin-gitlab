import { describe, expect, it } from "vitest";
import {
  DEFAULT_RELEASE_ORDER,
  DEFAULT_RELEASE_SORT,
  filterReleases,
  releaseArchiveUrl,
  releaseSort,
  releaseTime,
  releaseTitle,
  releaseUrl,
} from "./releases";
import type { TagRelease } from "../types";

function release(tagName: string, overrides: Partial<TagRelease> = {}): TagRelease {
  return { tag_name: tagName, name: "", description: "", ...overrides };
}

describe("releaseSort", () => {
  it("falls back to released_at/desc for missing or invalid values", () => {
    expect(releaseSort()).toEqual({
      orderBy: DEFAULT_RELEASE_ORDER,
      sort: DEFAULT_RELEASE_SORT,
    });
    expect(releaseSort("nope", "sideways")).toEqual({
      orderBy: DEFAULT_RELEASE_ORDER,
      sort: DEFAULT_RELEASE_SORT,
    });
  });

  it("keeps valid values", () => {
    expect(releaseSort("created_at", "asc")).toEqual({ orderBy: "created_at", sort: "asc" });
  });
});

describe("filterReleases", () => {
  const items = [
    release("v1.0.2", { name: "Spring release" }),
    release("v1.0.0", { name: "Initial" }),
  ];

  it("returns the input untouched for an empty keyword", () => {
    expect(filterReleases(items, "  ")).toBe(items);
  });

  it("matches tag name or release title case-insensitively", () => {
    expect(filterReleases(items, "V1.0.2").map((item) => item.tag_name)).toEqual(["v1.0.2"]);
    expect(filterReleases(items, "spring").map((item) => item.tag_name)).toEqual(["v1.0.2"]);
  });
});

describe("release helpers", () => {
  it("builds the release detail url with an encoded tag", () => {
    expect(releaseUrl("https://gitlab.example.com/group/app/", "release/1.0")).toBe(
      "https://gitlab.example.com/group/app/-/releases/release%2F1.0",
    );
  });

  it("builds the archive url", () => {
    expect(releaseArchiveUrl("https://gitlab.example.com/group/app", "v1.0.0")).toBe(
      "https://gitlab.example.com/group/app/-/archive/v1.0.0/v1.0.0.zip",
    );
  });

  it("falls back to the tag name when the release has no title", () => {
    expect(releaseTitle(release("v1.0.0"))).toBe("v1.0.0");
    expect(releaseTitle(release("v1.0.0", { name: "Spring" }))).toBe("Spring");
  });

  it("prefers released_at over created_at", () => {
    expect(releaseTime(release("v1", { released_at: "2026-01-02", created_at: "2026-01-01" }))).toBe(
      "2026-01-02",
    );
    expect(releaseTime(release("v1", { created_at: "2026-01-01" }))).toBe("2026-01-01");
    expect(releaseTime(release("v1"))).toBe("");
  });
});

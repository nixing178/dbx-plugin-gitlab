import { describe, expect, it } from "vitest";
import {
  DEFAULT_TAG_ORDER,
  DEFAULT_TAG_SORT,
  filterTags,
  tagArchiveUrl,
  tagCommitTitle,
  tagMessage,
  tagReleaseUrl,
  tagShortSha,
  tagSort,
  tagTreeUrl,
} from "./tags";
import type { Tag } from "../types";

function tag(name: string, overrides: Partial<Tag> = {}): Tag {
  return {
    name,
    message: "",
    protected: false,
    target: "",
    commit: null,
    release: null,
    ...overrides,
  };
}

describe("tagSort", () => {
  it("falls back to updated/desc for missing or invalid values", () => {
    expect(tagSort()).toEqual({ orderBy: DEFAULT_TAG_ORDER, sort: DEFAULT_TAG_SORT });
    expect(tagSort("nope", "sideways")).toEqual({
      orderBy: DEFAULT_TAG_ORDER,
      sort: DEFAULT_TAG_SORT,
    });
  });

  it("keeps valid values", () => {
    expect(tagSort("name", "asc")).toEqual({ orderBy: "name", sort: "asc" });
    expect(tagSort("version", "desc")).toEqual({ orderBy: "version", sort: "desc" });
  });
});

describe("filterTags", () => {
  const items = [tag("v1.0.13.22"), tag("v1.0.12.1"), tag("release-2026")];

  it("returns the input untouched for an empty keyword", () => {
    expect(filterTags(items, "   ")).toBe(items);
  });

  it("matches case-insensitively on the tag name", () => {
    expect(filterTags(items, "V1.0.12").map((item) => item.name)).toEqual(["v1.0.12.1"]);
    expect(filterTags(items, "release").map((item) => item.name)).toEqual(["release-2026"]);
  });
});

describe("tag urls", () => {
  it("encodes slashes and hashes in the tag name", () => {
    expect(tagTreeUrl("https://gitlab.example.com/group/app/", "release/1.0#rc")).toBe(
      "https://gitlab.example.com/group/app/-/tree/release%2F1.0%23rc",
    );
  });

  it("builds the archive download url", () => {
    expect(tagArchiveUrl("https://gitlab.example.com/group/app", "v1.0.0")).toBe(
      "https://gitlab.example.com/group/app/-/archive/v1.0.0/v1.0.0.zip",
    );
  });

  it("builds the new release url with the tag name", () => {
    expect(tagReleaseUrl("https://gitlab.example.com/group/app", "v1.0.0")).toBe(
      "https://gitlab.example.com/group/app/-/releases/new?tag_name=v1.0.0",
    );
  });
});

describe("tag display helpers", () => {
  it("prefers the commit short id and falls back to target", () => {
    expect(
      tagShortSha(
        tag("v1", {
          commit: {
            id: "ea72b03ed8b7305ec031705e5e337924c2cd4bde",
            short_id: "ea72b03e",
          } as Tag["commit"],
        }),
      ),
    ).toBe("ea72b03e");
    expect(tagShortSha(tag("v1", { target: "ea72b03ed8b7" }))).toBe("ea72b03e");
    expect(tagShortSha(tag("v1"))).toBe("");
  });

  it("uses only the annotation message for the note box", () => {
    expect(tagMessage(tag("v1", { message: "release v1" }))).toBe("release v1");
    expect(tagMessage(tag("v1", { commit: { title: "更新minio地址" } as Tag["commit"] }))).toBe("");
    expect(tagMessage(tag("v1"))).toBe("");
  });

  it("reads the commit title for the meta line", () => {
    expect(tagCommitTitle(tag("v1", { commit: { title: "更新minio地址" } as Tag["commit"] }))).toBe(
      "更新minio地址",
    );
    expect(tagCommitTitle(tag("v1"))).toBe("");
  });
});

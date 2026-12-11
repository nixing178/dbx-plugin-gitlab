import { describe, expect, it } from "vitest";
import {
  filterPackages,
  npmInstallCommand,
  npmRegistryUrl,
  npmrcSnippet,
  packageFileSize,
  packageScope,
  packageShortName,
  packageTypeKey,
  packageWebUrl,
} from "./packages";
import type { Package } from "../types";

function pkg(name: string, version: string): Package {
  return {
    id: 1,
    name,
    version,
    package_type: "npm",
    status: "default",
    _links: { web_path: "", delete_api_path: "" },
    created_at: "",
    last_downloaded_at: null,
    creator_id: 0,
    tags: [],
  };
}

describe("packageTypeKey", () => {
  it("maps known types to their i18n key", () => {
    expect(packageTypeKey("npm")).toBe("packageType_npm");
    expect(packageTypeKey("MAVEN")).toBe("packageType_maven");
  });

  it("falls back to generic for unknown or empty types", () => {
    expect(packageTypeKey("")).toBe("packageType_generic");
    expect(packageTypeKey("unknown-type")).toBe("packageType_generic");
  });
});

describe("filterPackages", () => {
  const items = [pkg("@jinyi/dimina-container-sdk", "1.9.3-beta.2"), pkg("@jinyi/ui", "2.0.0")];

  it("returns the input untouched for an empty keyword", () => {
    expect(filterPackages(items, "  ")).toBe(items);
  });

  it("matches package name or version case-insensitively", () => {
    expect(filterPackages(items, "SDK").map((item) => item.name)).toEqual([
      "@jinyi/dimina-container-sdk",
    ]);
    expect(filterPackages(items, "2.0.0").map((item) => item.name)).toEqual(["@jinyi/ui"]);
  });
});

describe("package name helpers", () => {
  it("splits scope and short name", () => {
    expect(packageShortName("@jinyi/dimina-container-sdk")).toBe("dimina-container-sdk");
    expect(packageScope("@jinyi/dimina-container-sdk")).toBe("@jinyi");
  });

  it("handles names without a scope", () => {
    expect(packageShortName("plain-pkg")).toBe("plain-pkg");
    expect(packageScope("plain-pkg")).toBe("");
  });
});

describe("package urls and commands", () => {
  it("builds the web url from the API web_path", () => {
    expect(packageWebUrl("https://gitlab.example.com/", "/group/app/-/packages/2")).toBe(
      "https://gitlab.example.com/group/app/-/packages/2",
    );
    expect(packageWebUrl("", "/x")).toBe("");
  });

  it("builds the project npm registry url with an encoded path", () => {
    expect(npmRegistryUrl("https://gitlab.example.com", "group/app")).toBe(
      "https://gitlab.example.com/api/v4/projects/group%2Fapp/packages/npm/",
    );
  });

  it("builds the npm install command", () => {
    const registry = "https://gitlab.example.com/api/v4/projects/group%2Fapp/packages/npm/";
    expect(npmInstallCommand(registry, "@jinyi/sdk", "1.9.3")).toBe(
      `npm install @jinyi/sdk@1.9.3 --registry=${registry}`,
    );
    expect(npmInstallCommand("", "@jinyi/sdk", "1.9.3")).toBe("");
  });

  it("builds the .npmrc snippet with an optional scope line", () => {
    const registry = "https://gitlab.example.com/api/v4/projects/group%2Fapp/packages/npm/";
    expect(npmrcSnippet(registry, "@jinyi")).toBe(
      `registry=${registry}\n@jinyi:registry=${registry}`,
    );
    expect(npmrcSnippet(registry, "")).toBe(`registry=${registry}`);
  });
});

describe("packageFileSize", () => {
  it("formats bytes with sensible units", () => {
    expect(packageFileSize(0)).toBe("-");
    expect(packageFileSize(512)).toBe("512 B");
    expect(packageFileSize(596650)).toBe("582.7 KB");
    expect(packageFileSize(5 * 1024 * 1024)).toBe("5.0 MB");
  });
});

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { describeError, gitlabApi } from "../api";
import { locale, t, type MessageKey } from "../i18n";
import { copyText } from "../lib/clipboard";
import { saveBase64File } from "../lib/download";
import { relativeTime } from "../lib/format";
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
  PACKAGE_TYPES,
  type PackageType,
} from "../lib/packages";
import ConfirmAction from "./ConfirmAction.vue";
import Icon from "./Icon.vue";
import type { GitLabProject, Package, PackageFile } from "../types";

const props = withDefaults(
  defineProps<{
    project: GitLabProject;
    search: string;
    packageType?: string;
    readOnly?: boolean;
  }>(),
  { packageType: "", readOnly: false },
);

const emit = defineEmits<{
  "update:search": [value: string];
  "update:package-type": [value: string];
}>();

const COPIED_MS = 1500;
const SEARCH_DEBOUNCE_MS = 250;

const packages = ref<Package[]>([]);
const page = ref(1);
const hasMore = ref(false);
const total = ref(0);
const loading = ref(false);
const error = ref("");
const keyword = ref(props.search);
const toast = ref("");
const downloading = ref("");

const filesTarget = ref<Package | null>(null);
const files = ref<PackageFile[]>([]);
const filesLoading = ref(false);
const filesError = ref("");

const deleteTarget = ref<Package | null>(null);
const deleteBusy = ref(false);

let toastTimer: number | undefined;
let searchTimer: number | undefined;

const visible = computed(() => filterPackages(packages.value, props.search));
const webUrl = computed(() => (props.project.web_url || "").replace(/\/+$/, ""));
const registry = computed(() =>
  npmRegistryUrl(webUrl.value, props.project.path_with_namespace),
);

const typeLabels: Record<string, MessageKey> = {
  "": "packageTypeAll",
  npm: "packageType_npm",
  maven: "packageType_maven",
  nuget: "packageType_nuget",
  pypi: "packageType_pypi",
  composer: "packageType_composer",
  conan: "packageType_conan",
  generic: "packageType_generic",
  golang: "packageType_golang",
  helm: "packageType_helm",
  rpm: "packageType_rpm",
  debian: "packageType_debian",
};

function flash(message: string): void {
  toast.value = message;
  window.clearTimeout(toastTimer);
  toastTimer = window.setTimeout(() => {
    if (toast.value === message) toast.value = "";
  }, COPIED_MS);
}

async function load(reset = true): Promise<void> {
  if (loading.value && !reset) return;
  loading.value = true;
  error.value = "";
  if (reset) page.value = 1;
  try {
    const result = await gitlabApi.packages(props.project.path_with_namespace, {
      packageType: props.packageType,
      search: props.search,
      page: page.value,
      perPage: 20,
    });
    packages.value = reset ? result.items : [...packages.value, ...result.items];
    hasMore.value = result.has_more;
    total.value = result.total || packages.value.length;
  } catch (err) {
    error.value = describeError(err);
  } finally {
    loading.value = false;
  }
}

function loadMore(): void {
  page.value += 1;
  void load(false);
}

function applySearch(): void {
  const next = keyword.value.trim();
  if (next !== props.search) emit("update:search", next);
}

function submitSearch(): void {
  window.clearTimeout(searchTimer);
  applySearch();
}

function onTypeChange(event: Event): void {
  emit("update:package-type", (event.target as HTMLSelectElement).value);
}

async function copyText_(text: string, message: string): Promise<void> {
  if (await copyText(text)) flash(message);
}

async function copyInstall(pkg: Package): Promise<void> {
  const command = npmInstallCommand(registry.value, pkg.name, pkg.version);
  if (command) await copyText_(command, t("packageInstallCopied"));
}

async function copyNpmrc(): Promise<void> {
  const snippet = npmrcSnippet(registry.value, packageScope(visible.value[0]?.name ?? ""));
  if (snippet) await copyText_(snippet, t("packageNpmrcCopied"));
}

async function openFiles(pkg: Package): Promise<void> {
  filesTarget.value = pkg;
  files.value = [];
  filesError.value = "";
  filesLoading.value = true;
  try {
    files.value = await gitlabApi.packageFiles(props.project.path_with_namespace, pkg.id);
  } catch (err) {
    filesError.value = describeError(err);
  } finally {
    filesLoading.value = false;
  }
}

async function downloadFile(file: PackageFile): Promise<void> {
  const target = filesTarget.value;
  if (!target || downloading.value) return;
  downloading.value = file.file_name;
  filesError.value = "";
  try {
    const payload = await gitlabApi.packageFileDownload(
      props.project.path_with_namespace,
      target.id,
      file.id,
    );
    if (payload.too_large) {
      filesError.value = t("packageFileTooLarge");
      return;
    }
    const result = await saveBase64File(
      payload.filename || file.file_name,
      payload.data,
      "application/octet-stream",
    );
    if (result.saved) {
      flash(t("tagDownloaded"));
      return;
    }
    if (result.unsupported) {
      const link = packageWebUrl(webUrl.value, target._links?.web_path ?? "");
      if (link && (await copyText(link))) flash(t("packageLinkCopied"));
    }
  } catch (err) {
    filesError.value = describeError(err);
  } finally {
    downloading.value = "";
  }
}

async function confirmDelete(): Promise<void> {
  const target = deleteTarget.value;
  if (!target) return;
  deleteBusy.value = true;
  error.value = "";
  try {
    await gitlabApi.deletePackage(props.project.path_with_namespace, target.id);
    deleteTarget.value = null;
    flash(t("packageDeleted"));
    await load(true);
  } catch (err) {
    error.value = describeError(err);
  } finally {
    deleteBusy.value = false;
  }
}

/** 菜单项点完后用冒泡关掉对应的 <details>。 */
function closeMenu(event: Event): void {
  const details = (event.currentTarget as HTMLElement | null)?.closest("details");
  if (details) details.open = false;
}

/** <details> 不处理外部点击，点空白时统一收起。 */
function onDocumentClick(event: MouseEvent): void {
  const target = event.target as HTMLElement | null;
  if (target?.closest(".gl-packages .gl-menu")) return;
  document.querySelectorAll<HTMLDetailsElement>(".gl-packages .gl-menu[open]").forEach((item) => {
    item.open = false;
  });
}

watch(
  () => [props.project.path_with_namespace, props.search, props.packageType],
  () => void load(true),
);

watch(
  () => props.search,
  (value) => {
    if (value !== keyword.value.trim()) keyword.value = value;
  },
);

watch(keyword, () => {
  window.clearTimeout(searchTimer);
  searchTimer = window.setTimeout(applySearch, SEARCH_DEBOUNCE_MS);
});

onMounted(() => {
  document.addEventListener("click", onDocumentClick);
  void load(true);
});

onBeforeUnmount(() => {
  document.removeEventListener("click", onDocumentClick);
  window.clearTimeout(searchTimer);
  window.clearTimeout(toastTimer);
});
</script>

<template>
  <section class="gl-packages gl-members">
    <header class="gl-members-head">
      <div class="gl-members-title">
        <h2>{{ t("packages") }}</h2>
        <p>{{ t("packagesIntro") }}</p>
      </div>
      <div class="gl-members-actions">
        <span v-if="toast" class="muted small">{{ toast }}</span>
        <button
          class="gl-btn"
          type="button"
          :title="t('packageCopyNpmrc')"
          @click="copyNpmrc"
        >
          {{ t("packageCopyNpmrc") }}
        </button>
        <button
          class="gl-icon-btn"
          type="button"
          :disabled="loading"
          :title="t('refresh')"
          :aria-label="t('refresh')"
          @click="load(true)"
        >
          <Icon name="refresh" :size="16" />
        </button>
      </div>
    </header>

    <nav class="project-tabs gl-members-tabs" role="navigation">
      <button class="active" type="button" aria-current="page">
        {{ t("packages") }}<span class="gl-tab-count">{{ total }}</span>
      </button>
    </nav>

    <div class="gl-mr-filters">
      <label class="gl-scope-field">
        <Icon name="funnel" :size="14" />
        <select :value="packageType" :aria-label="t('packageTypeFilter')" @change="onTypeChange">
          <option v-for="type in PACKAGE_TYPES" :key="type" :value="type">
            {{ t(typeLabels[type] ?? 'packageTypeAll') }}
          </option>
        </select>
      </label>

      <label class="search-field gl-mr-search">
        <Icon name="search" :size="15" />
        <input
          v-model="keyword"
          type="search"
          :placeholder="t('packageFilter')"
          @keydown.enter="submitSearch"
        />
      </label>
    </div>

    <div v-if="error" class="error-banner">
      <span class="grow">{{ error }}</span>
      <button class="btn ghost" type="button" @click="load(true)">{{ t("retry") }}</button>
    </div>

    <div class="card gl-members-card">
      <div v-if="loading && !packages.length" class="loading">{{ t("loading") }}</div>
      <div v-else-if="!visible.length" class="empty">
        {{ search ? t("noSearchResults") : t("noPackages") }}
      </div>
      <div v-else class="list">
        <div v-for="pkg in visible" :key="pkg.id" class="list-item gl-package-row">
          <Icon class="gl-package-icon" name="package" :size="15" />

          <div class="grow">
            <div class="title gl-package-line">
              <span v-if="packageScope(pkg.name)" class="muted mono">
                {{ packageScope(pkg.name) }}/
              </span>
              <span class="gl-package-name mono">{{ packageShortName(pkg.name) }}</span>
              <span class="badge" data-tone="info">{{ pkg.version }}</span>
              <span class="badge" data-tone="neutral">{{ t(packageTypeKey(pkg.package_type) as MessageKey) }}</span>
              <span v-for="tag in pkg.tags" :key="tag.id" class="badge" data-tone="success">
                {{ tag.name }}
              </span>
            </div>

            <div class="sub gl-package-meta">
              <span class="mono">{{ pkg.name }}</span>
              <span v-if="pkg.created_at" class="muted">
                · {{ relativeTime(pkg.created_at, locale) }}
              </span>
              <span v-if="pkg.last_downloaded_at" class="muted">
                · {{ t("packageLastDownloaded", { time: relativeTime(pkg.last_downloaded_at, locale) }) }}
              </span>
            </div>
          </div>

          <div class="right gl-package-actions">
            <button class="gl-btn" type="button" @click="openFiles(pkg)">
              {{ t("packageFiles") }}
            </button>

            <details class="gl-menu">
              <summary class="gl-icon-btn" :aria-label="t('packageActions')" :title="t('packageActions')">
                <Icon name="more" :size="14" />
              </summary>
              <div class="gl-menu-list">
                <button
                  v-if="pkg.package_type === 'npm'"
                  type="button"
                  @click="closeMenu($event); copyInstall(pkg)"
                >
                  {{ t("packageCopyInstall") }}
                </button>
                <button
                  type="button"
                  @click="closeMenu($event); copyText_(pkg.name, t('packageNameCopied'))"
                >
                  {{ t("packageCopyName") }}
                </button>
              </div>
            </details>

            <button
              class="gl-icon-btn"
              type="button"
              :disabled="readOnly"
              :title="readOnly ? t('readOnlyActionHint') : t('packageDelete')"
              :aria-label="t('packageDelete')"
              @click="deleteTarget = pkg"
            >
              <Icon name="trash" :size="14" />
            </button>
          </div>
        </div>
      </div>
    </div>

    <div v-if="hasMore" class="footer-note">
      <button class="btn" type="button" :disabled="loading" @click="loadMore">
        {{ loading ? t("loading") : t("loadMore") }}
      </button>
    </div>

    <div v-if="filesTarget" class="overlay" @click.self="filesTarget = null">
      <section class="modal" role="dialog" aria-modal="true">
        <header class="modal-head">
          <h2>{{ filesTarget.name }} {{ filesTarget.version }}</h2>
          <button class="btn ghost" type="button" @click="filesTarget = null">×</button>
        </header>

        <div class="modal-body">
          <p v-if="filesError" class="error-text">{{ filesError }}</p>
          <div v-if="filesLoading" class="loading">{{ t("loading") }}</div>
          <div v-else-if="!files.length" class="empty">{{ t("packageNoFiles") }}</div>
          <div v-else class="list">
            <div v-for="file in files" :key="file.id" class="list-item gl-package-file">
              <Icon name="file" :size="14" />
              <div class="grow">
                <div class="title mono gl-package-file-name">{{ file.file_name }}</div>
                <div class="sub">
                  {{ packageFileSize(file.size) }}
                  <span v-if="file.file_sha1" class="muted mono">
                    · {{ file.file_sha1.slice(0, 12) }}
                  </span>
                </div>
              </div>
              <button
                class="gl-btn"
                type="button"
                :disabled="downloading === file.file_name"
                @click="downloadFile(file)"
              >
                {{ downloading === file.file_name ? t("loading") : t("download") }}
              </button>
            </div>
          </div>
        </div>

        <footer class="modal-foot">
          <button class="btn" type="button" @click="filesTarget = null">{{ t("close") }}</button>
        </footer>
      </section>
    </div>

    <ConfirmAction
      v-if="deleteTarget"
      :title="t('packageDeleteTitle')"
      :detail="t('packageDeleteDetail', { name: `${deleteTarget.name} ${deleteTarget.version}` })"
      :confirm-label="t('packageDelete')"
      :busy="deleteBusy"
      @confirm="confirmDelete"
      @cancel="deleteTarget = null"
    />
  </section>
</template>

<style scoped>
.gl-package-row {
  align-items: flex-start;
  gap: 10px;
}

.gl-package-icon {
  color: var(--muted);
  margin-top: 2px;
}

.gl-package-line {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.gl-package-name {
  font-size: 13.5px;
}

.gl-package-meta {
  display: flex;
  align-items: baseline;
  gap: 6px;
  flex-wrap: wrap;
}

.gl-package-actions {
  display: flex;
  align-items: center;
  gap: 6px;
}

.gl-package-file {
  align-items: center;
  gap: 10px;
}

.gl-package-file-name {
  font-size: 12.5px;
  word-break: break-all;
}
</style>

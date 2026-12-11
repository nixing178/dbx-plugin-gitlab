<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { describeError, gitlabApi } from "../api";
import { locale, t, type MessageKey } from "../i18n";
import { copyText } from "../lib/clipboard";
import { saveBase64File } from "../lib/download";
import { formatDateTime, relativeTime } from "../lib/format";
import {
  filterReleases,
  releaseArchiveUrl,
  releaseSort,
  releaseTime,
  releaseTitle,
  releaseUrl,
  RELEASE_ORDER_BYS,
  type ReleaseOrderBy,
} from "../lib/releases";
import ConfirmAction from "./ConfirmAction.vue";
import Icon from "./Icon.vue";
import MarkdownBlock from "./MarkdownBlock.vue";
import type { GitLabProject, TagRelease } from "../types";

const props = withDefaults(
  defineProps<{
    project: GitLabProject;
    search: string;
    orderBy?: string;
    sort?: string;
    readOnly?: boolean;
  }>(),
  { orderBy: "", sort: "", readOnly: false },
);

const emit = defineEmits<{
  "update:search": [value: string];
  "update:order-by": [value: string];
  "update:sort": [value: string];
  "open-commit": [sha: string];
}>();

const COPIED_MS = 1500;
const SEARCH_DEBOUNCE_MS = 250;

const releases = ref<TagRelease[]>([]);
const page = ref(1);
const hasMore = ref(false);
const total = ref(0);
const loading = ref(false);
const error = ref("");
const keyword = ref(props.search);
const toast = ref("");
const downloading = ref("");

const editTarget = ref<TagRelease | null>(null);
const editTitle = ref("");
const editNotes = ref("");
const editBusy = ref(false);
const editError = ref("");

const deleteTarget = ref<TagRelease | null>(null);
const deleteBusy = ref(false);

let toastTimer: number | undefined;
let searchTimer: number | undefined;

const sortState = computed(() => releaseSort(props.orderBy, props.sort));
const visible = computed(() => filterReleases(releases.value, props.search));
const webUrl = computed(() => (props.project.web_url || "").replace(/\/+$/, ""));

const orderLabels: Record<ReleaseOrderBy, MessageKey> = {
  released_at: "releaseSortReleasedAt",
  created_at: "releaseSortCreatedAt",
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
    const result = await gitlabApi.releases(props.project.path_with_namespace, {
      search: props.search,
      orderBy: sortState.value.orderBy,
      sort: sortState.value.sort,
      page: page.value,
      perPage: 20,
    });
    releases.value = reset ? result.items : [...releases.value, ...result.items];
    hasMore.value = result.has_more;
    total.value = result.total || releases.value.length;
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

function onOrderChange(event: Event): void {
  emit("update:order-by", (event.target as HTMLSelectElement).value);
}

function toggleSort(): void {
  emit("update:sort", sortState.value.sort === "asc" ? "desc" : "asc");
}

async function copyLink(release: TagRelease): Promise<void> {
  if (await copyText(releaseUrl(webUrl.value, release.tag_name))) flash(t("releaseLinkCopied"));
}

async function downloadArchive(release: TagRelease): Promise<void> {
  if (downloading.value) return;
  downloading.value = release.tag_name;
  error.value = "";
  try {
    const archive = await gitlabApi.tagArchive(props.project.path_with_namespace, release.tag_name);
    if (archive.too_large) {
      error.value = t("tagArchiveTooLarge");
      return;
    }
    const result = await saveBase64File(
      archive.filename || `${release.tag_name}.zip`,
      archive.data,
      "application/zip",
    );
    if (result.saved) {
      flash(t("tagDownloaded"));
      return;
    }
    if (result.unsupported) {
      if (await copyText(releaseArchiveUrl(webUrl.value, release.tag_name))) {
        flash(t("tagDownloadLinkCopied"));
      }
    }
  } catch (err) {
    error.value = describeError(err);
  } finally {
    downloading.value = "";
  }
}

function startEdit(release: TagRelease): void {
  editTarget.value = release;
  editTitle.value = releaseTitle(release);
  editNotes.value = release.description ?? "";
  editError.value = "";
}

async function submitEdit(): Promise<void> {
  const target = editTarget.value;
  if (!target) return;
  editBusy.value = true;
  editError.value = "";
  try {
    await gitlabApi.updateRelease({
      projectId: props.project.path_with_namespace,
      tagName: target.tag_name,
      title: editTitle.value.trim(),
      description: editNotes.value,
    });
    editTarget.value = null;
    flash(t("releaseUpdated"));
    await load(true);
  } catch (err) {
    editError.value = describeError(err);
  } finally {
    editBusy.value = false;
  }
}

async function confirmDelete(): Promise<void> {
  const target = deleteTarget.value;
  if (!target) return;
  deleteBusy.value = true;
  error.value = "";
  try {
    await gitlabApi.deleteRelease(props.project.path_with_namespace, target.tag_name);
    deleteTarget.value = null;
    flash(t("releaseDeleted"));
    await load(true);
  } catch (err) {
    error.value = describeError(err);
  } finally {
    deleteBusy.value = false;
  }
}

function openCommit(release: TagRelease): void {
  const sha = release.commit?.id;
  if (sha) emit("open-commit", sha);
}

/** 菜单项点完后用冒泡关掉对应的 <details>。 */
function closeMenu(event: Event): void {
  const details = (event.currentTarget as HTMLElement | null)?.closest("details");
  if (details) details.open = false;
}

/** <details> 不处理外部点击，点空白时统一收起。 */
function onDocumentClick(event: MouseEvent): void {
  const target = event.target as HTMLElement | null;
  if (target?.closest(".gl-releases .gl-menu")) return;
  document.querySelectorAll<HTMLDetailsElement>(".gl-releases .gl-menu[open]").forEach((item) => {
    item.open = false;
  });
}

watch(
  () => [props.project.path_with_namespace, props.search, props.orderBy, props.sort],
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
  <section class="gl-releases gl-members">
    <header class="gl-members-head">
      <div class="gl-members-title">
        <h2>{{ t("releases") }}</h2>
        <p>{{ t("releasesIntro") }}</p>
      </div>
      <div class="gl-members-actions">
        <span v-if="toast" class="muted small">{{ toast }}</span>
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
        {{ t("releases") }}<span class="gl-tab-count">{{ total }}</span>
      </button>
    </nav>

    <div class="gl-mr-filters">
      <label class="search-field gl-mr-search">
        <Icon name="search" :size="15" />
        <input
          v-model="keyword"
          type="search"
          :placeholder="t('releaseFilter')"
          @keydown.enter="submitSearch"
        />
      </label>

      <div class="gl-mr-sort">
        <select
          class="select"
          :value="sortState.orderBy"
          :aria-label="t('releaseSortBy')"
          @change="onOrderChange"
        >
          <option v-for="orderBy in RELEASE_ORDER_BYS" :key="orderBy" :value="orderBy">
            {{ t(orderLabels[orderBy]) }}
          </option>
        </select>
        <button
          class="gl-icon-btn"
          type="button"
          :title="sortState.sort === 'asc' ? t('mrSortAsc') : t('mrSortDesc')"
          :aria-label="sortState.sort === 'asc' ? t('mrSortAsc') : t('mrSortDesc')"
          @click="toggleSort"
        >
          <Icon name="sort" :size="15" :class="{ 'gl-sort-asc': sortState.sort === 'asc' }" />
        </button>
      </div>
    </div>

    <div v-if="error" class="error-banner">
      <span class="grow">{{ error }}</span>
      <button class="btn ghost" type="button" @click="load(true)">{{ t("retry") }}</button>
    </div>

    <div class="card gl-members-card">
      <div v-if="loading && !releases.length" class="loading">{{ t("loading") }}</div>
      <div v-else-if="!visible.length" class="empty">
        {{ search ? t("noSearchResults") : t("noReleases") }}
      </div>
      <div v-else class="list">
        <div v-for="release in visible" :key="release.tag_name" class="list-item gl-release-row">
          <div class="grow">
            <div class="title gl-release-line">
              <span class="gl-release-name">{{ releaseTitle(release) }}</span>
              <span class="badge" data-tone="info">{{ release.tag_name }}</span>
              <span v-if="release.upcoming_release" class="badge" data-tone="warning">
                {{ t("releaseUpcoming") }}
              </span>
            </div>

            <div class="sub gl-release-meta">
              <span v-if="release.author" class="gl-release-author">
                {{ release.author.name || release.author.username }}
              </span>
              <span v-if="releaseTime(release)" class="muted">
                · {{ relativeTime(releaseTime(release), locale) }}
              </span>
              <button
                v-if="release.commit"
                class="link-btn mono small"
                type="button"
                :title="t('commit')"
                @click="openCommit(release)"
              >
                · {{ release.commit.short_id || release.commit.id.slice(0, 8) }}
              </button>
            </div>

            <div v-if="release.description" class="gl-release-notes">
              <MarkdownBlock :source="release.description" />
            </div>
          </div>

          <div class="right gl-release-actions">
            <button
              class="gl-btn"
              type="button"
              :disabled="readOnly"
              :title="readOnly ? t('readOnlyActionHint') : t('releaseEdit')"
              @click="startEdit(release)"
            >
              {{ t("releaseEdit") }}
            </button>

            <details class="gl-menu">
              <summary class="gl-icon-btn" :aria-label="t('tagDownload')" :title="t('tagDownload')">
                <Icon name="download" :size="14" />
              </summary>
              <div class="gl-menu-list">
                <button
                  type="button"
                  :disabled="downloading === release.tag_name"
                  @click="closeMenu($event); downloadArchive(release)"
                >
                  {{ downloading === release.tag_name ? t("loading") : t("tagDownloadZip") }}
                </button>
                <button type="button" @click="closeMenu($event); copyLink(release)">
                  {{ t("releaseCopyLink") }}
                </button>
              </div>
            </details>

            <button
              class="gl-icon-btn"
              type="button"
              :disabled="readOnly"
              :title="readOnly ? t('readOnlyActionHint') : t('releaseDelete')"
              :aria-label="t('releaseDelete')"
              @click="deleteTarget = release"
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

    <div v-if="editTarget" class="overlay" @click.self="!editBusy && (editTarget = null)">
      <section class="modal" role="dialog" aria-modal="true">
        <header class="modal-head">
          <h2>{{ t("releaseEdit") }}</h2>
          <button class="btn ghost" type="button" :disabled="editBusy" @click="editTarget = null">
            ×
          </button>
        </header>

        <div class="modal-body">
          <p v-if="editError" class="error-text">{{ editError }}</p>

          <div class="field">
            <label>{{ t("tagReleaseTag") }}</label>
            <input class="input mono" type="text" :value="editTarget.tag_name" readonly />
          </div>
          <div class="field">
            <label>{{ t("tagReleaseTitle") }}</label>
            <input v-model="editTitle" class="input" type="text" />
          </div>
          <div class="field">
            <label>{{ t("tagReleaseNotes") }}</label>
            <textarea v-model="editNotes" class="textarea" rows="6"></textarea>
          </div>
        </div>

        <footer class="modal-foot">
          <button
            class="btn primary"
            type="button"
            :disabled="editBusy || !editTitle.trim()"
            @click="submitEdit"
          >
            {{ editBusy ? t("loading") : t("save") }}
          </button>
          <button class="btn" type="button" :disabled="editBusy" @click="editTarget = null">
            {{ t("cancel") }}
          </button>
        </footer>
      </section>
    </div>

    <ConfirmAction
      v-if="deleteTarget"
      :title="t('releaseDeleteTitle')"
      :detail="t('releaseDeleteDetail', { name: deleteTarget.tag_name })"
      :confirm-label="t('releaseDelete')"
      :busy="deleteBusy"
      @confirm="confirmDelete"
      @cancel="deleteTarget = null"
    />
  </section>
</template>

<style scoped>
.gl-release-row {
  align-items: flex-start;
  gap: 12px;
}

.gl-release-line {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.gl-release-name {
  font-size: 15px;
  font-weight: 650;
}

.gl-release-meta {
  display: flex;
  align-items: baseline;
  gap: 6px;
  flex-wrap: wrap;
}

.gl-release-author {
  color: var(--text);
}

.gl-release-notes {
  margin-top: 8px;
  padding: 8px 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  background: var(--panel-soft);
  font-size: 12.5px;
}

.gl-release-actions {
  display: flex;
  align-items: center;
  gap: 6px;
}
</style>

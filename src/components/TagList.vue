<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { describeError, gitlabApi } from "../api";
import { locale, t, type MessageKey } from "../i18n";
import { copyText } from "../lib/clipboard";
import { saveBase64File } from "../lib/download";
import { relativeTime } from "../lib/format";
import {
  DEFAULT_TAG_ORDER,
  DEFAULT_TAG_SORT,
  filterTags,
  tagArchiveUrl,
  tagCommitTitle,
  tagMessage,
  tagShortSha,
  tagSort,
  tagTreeUrl,
  TAG_ORDER_BYS,
  type TagOrderBy,
} from "../lib/tags";
import ConfirmAction from "./ConfirmAction.vue";
import GitRefSelect from "./GitRefSelect.vue";
import Icon from "./Icon.vue";
import type { GitLabProject, Tag } from "../types";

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

const tags = ref<Tag[]>([]);
const page = ref(1);
const hasMore = ref(false);
const total = ref(0);
const loading = ref(false);
const error = ref("");
const keyword = ref(props.search);
const copied = ref("");
const toast = ref("");

const createOpen = ref(false);
const createName = ref("");
const createRef = ref("");
const createMessage = ref("");
const createBusy = ref(false);
const createError = ref("");

const deleteTarget = ref<Tag | null>(null);
const deleteBusy = ref(false);

const releaseTarget = ref<Tag | null>(null);
const releaseTitle = ref("");
const releaseNotes = ref("");
const releaseBusy = ref(false);
const releaseError = ref("");

const downloading = ref("");

let copiedTimer: number | undefined;
let searchTimer: number | undefined;
let toastTimer: number | undefined;

const sortState = computed(() => tagSort(props.orderBy, props.sort));
const visible = computed(() => filterTags(tags.value, props.search));
const webUrl = computed(() => (props.project.web_url || "").replace(/\/+$/, ""));

const orderLabels: Record<TagOrderBy, MessageKey> = {
  updated: "tagSortUpdated",
  name: "tagSortName",
  version: "tagSortVersion",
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
    const result = await gitlabApi.tags(props.project.path_with_namespace, {
      search: props.search,
      orderBy: sortState.value.orderBy,
      sort: sortState.value.sort,
      page: page.value,
      perPage: 30,
    });
    tags.value = reset ? result.items : [...tags.value, ...result.items];
    hasMore.value = result.has_more;
    total.value = result.total || tags.value.length;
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

/** 筛选只写路由，列表按服务端 search 重新拉，保证大仓库也能命中。 */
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

async function copyName(tag: Tag): Promise<void> {
  if (!(await copyText(tag.name))) return;
  copied.value = tag.name;
  window.clearTimeout(copiedTimer);
  copiedTimer = window.setTimeout(() => {
    if (copied.value === tag.name) copied.value = "";
  }, COPIED_MS);
}

function openCommit(tag: Tag): void {
  const sha = tag.commit?.id;
  if (sha) emit("open-commit", sha);
}

function startCreate(): void {
  createName.value = "";
  createRef.value = props.project.default_branch || "";
  createMessage.value = "";
  createError.value = "";
  createOpen.value = true;
}

async function submitCreate(): Promise<void> {
  createBusy.value = true;
  createError.value = "";
  try {
    await gitlabApi.createTag({
      projectId: props.project.path_with_namespace,
      tagName: createName.value.trim(),
      ref: createRef.value.trim(),
      tagMessage: createMessage.value,
    });
    createOpen.value = false;
    flash(t("tagCreated"));
    await load(true);
  } catch (err) {
    createError.value = describeError(err);
  } finally {
    createBusy.value = false;
  }
}

async function confirmDelete(): Promise<void> {
  const target = deleteTarget.value;
  if (!target) return;
  deleteBusy.value = true;
  error.value = "";
  try {
    await gitlabApi.deleteTag(props.project.path_with_namespace, target.name);
    deleteTarget.value = null;
    flash(t("tagDeleted"));
    await load(true);
  } catch (err) {
    error.value = describeError(err);
  } finally {
    deleteBusy.value = false;
  }
}

/** 下载源码包：走宿主保存对话框，避免 iframe 的下载限制。 */
async function downloadArchive(tag: Tag): Promise<void> {
  if (downloading.value) return;
  downloading.value = tag.name;
  error.value = "";
  try {
    const archive = await gitlabApi.tagArchive(props.project.path_with_namespace, tag.name);
    if (archive.too_large) {
      error.value = t("tagArchiveTooLarge");
      return;
    }
    const result = await saveBase64File(
      archive.filename || `${tag.name}.zip`,
      archive.data,
      "application/zip",
    );
    if (result.saved) {
      flash(t("tagDownloaded"));
      return;
    }
    if (result.unsupported) {
      // 宿主没有保存能力时，把下载地址复制给用户，由浏览器完成下载。
      if (await copyText(tagArchiveUrl(webUrl.value, tag.name))) {
        flash(t("tagDownloadLinkCopied"));
      }
    }
  } catch (err) {
    error.value = describeError(err);
  } finally {
    downloading.value = "";
  }
}

/** 「打开标签」在沙箱里无法新开窗口，改为复制链接，由用户自行粘贴。 */
async function copyTagLink(tag: Tag): Promise<void> {
  if (await copyText(tagTreeUrl(webUrl.value, tag.name))) flash(t("tagLinkCopied"));
}

function startRelease(tag: Tag): void {
  releaseTarget.value = tag;
  releaseTitle.value = tag.name;
  releaseNotes.value = tagMessage(tag);
  releaseError.value = "";
}

async function submitRelease(): Promise<void> {
  const target = releaseTarget.value;
  if (!target) return;
  releaseBusy.value = true;
  releaseError.value = "";
  try {
    await gitlabApi.createRelease({
      projectId: props.project.path_with_namespace,
      tagName: target.name,
      title: releaseTitle.value.trim(),
      description: releaseNotes.value,
    });
    releaseTarget.value = null;
    flash(t("tagReleaseCreated"));
    await load(true);
  } catch (err) {
    releaseError.value = describeError(err);
  } finally {
    releaseBusy.value = false;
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
  if (target?.closest(".gl-tags .gl-menu")) return;
  document.querySelectorAll<HTMLDetailsElement>(".gl-tags .gl-menu[open]").forEach((item) => {
    item.open = false;
  });
}

watch(
  () => [props.project.path_with_namespace, props.search, props.orderBy, props.sort],
  () => void load(true),
);

/** 外部改路由（返回、面包屑）时同步输入框，但不重复触发筛选。 */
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
  window.clearTimeout(copiedTimer);
  window.clearTimeout(searchTimer);
  window.clearTimeout(toastTimer);
});
</script>

<template>
  <section class="gl-tags gl-members">
    <header class="gl-members-head">
      <div class="gl-members-title">
        <h2>{{ t("tags") }}</h2>
        <p>{{ t("tagsIntro") }}</p>
      </div>
      <div class="gl-members-actions">
        <span v-if="toast" class="muted small">{{ toast }}</span>
        <button
          class="btn primary"
          type="button"
          :disabled="readOnly"
          :title="readOnly ? t('readOnlyActionHint') : ''"
          @click="startCreate"
        >
          {{ t("tagNew") }}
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
        {{ t("tags") }}<span class="gl-tab-count">{{ total }}</span>
      </button>
    </nav>

    <div class="gl-mr-filters">
      <label class="search-field gl-mr-search">
        <Icon name="search" :size="15" />
        <input
          v-model="keyword"
          type="search"
          :placeholder="t('tagFilter')"
          @keydown.enter="submitSearch"
        />
      </label>

      <div class="gl-mr-sort">
        <select
          class="select"
          :value="sortState.orderBy"
          :aria-label="t('tagSortBy')"
          @change="onOrderChange"
        >
          <option v-for="orderBy in TAG_ORDER_BYS" :key="orderBy" :value="orderBy">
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
      <div v-if="loading && !tags.length" class="loading">{{ t("loading") }}</div>
      <div v-else-if="!visible.length" class="empty">
        {{ search ? t("noSearchResults") : t("noTags") }}
      </div>
      <div v-else class="list">
        <div v-for="tag in visible" :key="tag.name" class="list-item gl-tag-row">
          <Icon class="gl-tag-icon" name="tag" :size="15" />

          <div class="grow">
            <div class="title gl-tag-line">
              <button
                class="mono gl-tag-name"
                type="button"
                :title="t('tagOpenDetail')"
                @click="openCommit(tag)"
              >
                {{ tag.name }}
              </button>
              <button
                class="gl-icon-btn gl-tag-copy"
                type="button"
                :title="copied === tag.name ? t('copied') : t('tagCopyName')"
                :aria-label="t('tagCopyName')"
                @click="copyName(tag)"
              >
                <Icon name="copy" :size="13" />
              </button>
              <span v-if="tag.protected" class="badge" data-tone="neutral">
                {{ t("branchProtected") }}
              </span>
            </div>

            <div class="sub gl-tag-meta">
              <button
                v-if="tag.commit"
                class="link-btn mono small"
                type="button"
                :title="t('commit')"
                @click="openCommit(tag)"
              >
                {{ tagShortSha(tag) }}
              </button>
              <span v-else class="mono small">{{ tagShortSha(tag) }}</span>
              <span v-if="tagCommitTitle(tag)" class="gl-tag-message" :title="tagCommitTitle(tag)">
                · {{ tagCommitTitle(tag) }}
              </span>
              <span v-if="tag.commit" class="muted">
                · {{ relativeTime(tag.commit.committed_date, locale) }}
              </span>
            </div>

            <p v-if="tagMessage(tag)" class="search-snippet gl-tag-note">{{ tagMessage(tag) }}</p>
          </div>

          <div class="right gl-tag-actions">
            <button
              class="gl-btn"
              type="button"
              :disabled="readOnly"
              :title="readOnly ? t('readOnlyActionHint') : t('tagCreateRelease')"
              @click="startRelease(tag)"
            >
              {{ tag.release ? t("tagEditRelease") : t("tagCreateRelease") }}
            </button>

            <details class="gl-menu">
              <summary class="gl-icon-btn" :aria-label="t('tagDownload')" :title="t('tagDownload')">
                <Icon name="download" :size="14" />
              </summary>
              <div class="gl-menu-list">
                <button
                  type="button"
                  :disabled="downloading === tag.name"
                  @click="closeMenu($event); downloadArchive(tag)"
                >
                  {{ downloading === tag.name ? t("loading") : t("tagDownloadZip") }}
                </button>
                <button type="button" @click="closeMenu($event); copyTagLink(tag)">
                  {{ t("tagCopyLink") }}
                </button>
              </div>
            </details>

            <button
              class="gl-icon-btn"
              type="button"
              :disabled="readOnly"
              :title="readOnly ? t('readOnlyActionHint') : t('tagDelete')"
              :aria-label="t('tagDelete')"
              @click="deleteTarget = tag"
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

    <div v-if="createOpen" class="overlay" @click.self="!createBusy && (createOpen = false)">
      <section class="modal" role="dialog" aria-modal="true">
        <header class="modal-head">
          <h2>{{ t("tagNew") }}</h2>
          <button class="btn ghost" type="button" :disabled="createBusy" @click="createOpen = false">
            ×
          </button>
        </header>

        <div class="modal-body">
          <p class="muted small">{{ t("tagNewIntro") }}</p>
          <p v-if="createError" class="error-text">{{ createError }}</p>

          <div class="field">
            <label>{{ t("tagNewName") }}</label>
            <input v-model="createName" class="input mono" type="text" />
          </div>
          <div class="field">
            <label>{{ t("tagNewFrom") }}</label>
            <GitRefSelect
              :project-id="project.path_with_namespace"
              :model-value="createRef"
              :clearable="false"
              @update:model-value="(value) => (createRef = value)"
            />
            <p class="muted small">{{ t("tagNewFromHint") }}</p>
          </div>
          <div class="field">
            <label>{{ t("tagNewMessage") }}</label>
            <textarea v-model="createMessage" class="textarea" rows="6"></textarea>
            <p class="muted small">{{ t("tagNewMessageHint") }}</p>
          </div>
        </div>

        <footer class="modal-foot">
          <button
            class="btn primary"
            type="button"
            :disabled="createBusy || !createName.trim() || !createRef.trim()"
            @click="submitCreate"
          >
            {{ createBusy ? t("loading") : t("tagNewSubmit") }}
          </button>
          <button class="btn" type="button" :disabled="createBusy" @click="createOpen = false">
            {{ t("cancel") }}
          </button>
        </footer>
      </section>
    </div>

    <div v-if="releaseTarget" class="overlay" @click.self="!releaseBusy && (releaseTarget = null)">
      <section class="modal" role="dialog" aria-modal="true">
        <header class="modal-head">
          <h2>{{ t("tagCreateRelease") }}</h2>
          <button class="btn ghost" type="button" :disabled="releaseBusy" @click="releaseTarget = null">
            ×
          </button>
        </header>

        <div class="modal-body">
          <p v-if="releaseError" class="error-text">{{ releaseError }}</p>

          <div class="field">
            <label>{{ t("tagReleaseTag") }}</label>
            <input class="input mono" type="text" :value="releaseTarget.name" readonly />
          </div>
          <div class="field">
            <label>{{ t("tagReleaseTitle") }}</label>
            <input v-model="releaseTitle" class="input" type="text" />
          </div>
          <div class="field">
            <label>{{ t("tagReleaseNotes") }}</label>
            <textarea v-model="releaseNotes" class="textarea" rows="6"></textarea>
          </div>
        </div>

        <footer class="modal-foot">
          <button
            class="btn primary"
            type="button"
            :disabled="releaseBusy || !releaseTitle.trim()"
            @click="submitRelease"
          >
            {{ releaseBusy ? t("loading") : t("tagReleaseSubmit") }}
          </button>
          <button class="btn" type="button" :disabled="releaseBusy" @click="releaseTarget = null">
            {{ t("cancel") }}
          </button>
        </footer>
      </section>
    </div>

    <ConfirmAction
      v-if="deleteTarget"
      :title="t('tagDeleteTitle')"
      :detail="t('tagDeleteDetail', { name: deleteTarget.name })"
      :confirm-label="t('tagDelete')"
      :busy="deleteBusy"
      @confirm="confirmDelete"
      @cancel="deleteTarget = null"
    />
  </section>
</template>

<style scoped>
.gl-tag-row {
  align-items: flex-start;
  gap: 10px;
}

.gl-tag-icon {
  color: var(--muted);
  margin-top: 2px;
}

.gl-tag-line {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.gl-tag-name {
  padding: 0;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  font-size: 13.5px;
  cursor: pointer;
}

.gl-tag-name:hover {
  color: var(--accent);
  text-decoration: underline;
}

.gl-tag-copy {
  min-width: 24px;
  height: 24px;
  padding: 0 4px;
}

.gl-tag-meta {
  display: flex;
  align-items: baseline;
  gap: 6px;
  min-width: 0;
}

.gl-tag-message {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: min(520px, 42vw);
}

.gl-tag-note {
  max-height: none;
  font-family: inherit;
  font-size: 12.5px;
  white-space: pre-wrap;
}

.gl-tag-actions {
  display: flex;
  align-items: center;
  gap: 6px;
}
</style>

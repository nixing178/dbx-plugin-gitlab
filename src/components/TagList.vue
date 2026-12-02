<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { describeError, gitlabApi } from "../api";
import { locale, t } from "../i18n";
import { copyText } from "../lib/clipboard";
import { relativeTime } from "../lib/format";
import type { GitLabProject, Tag } from "../types";
import ConfirmAction from "./ConfirmAction.vue";
import Icon from "./Icon.vue";

/** 输入即筛的防抖：只改路由，搜索请求由路由参数变化统一触发。 */
const SEARCH_DEBOUNCE_MS = 250;
const COPIED_MS = 1500;
const TOAST_MS = 2500;
const PAGE_SIZE = 50;

const props = withDefaults(
  defineProps<{
    project: GitLabProject;
    search: string;
    readOnly?: boolean;
  }>(),
  { readOnly: true },
);

const emit = defineEmits<{
  "update:search": [value: string];
  "new-tag": [];
  "open-tag": [name: string];
}>();

const tags = ref<Tag[]>([]);
/** 下一页页码；hasMore 来自 GitLab 的 X-Next-Page。 */
const page = ref(1);
const hasMore = ref(false);
const loading = ref(false);
const error = ref("");
const keyword = ref(props.search);
const copied = ref("");
const toast = ref("");
const deleting = ref("");
const deleteTarget = ref<Tag | null>(null);

let requestSeq = 0;
let copiedTimer: number | undefined;
let searchTimer: number | undefined;
let toastTimer: number | undefined;

const webUrl = computed(() => {
  const raw = props.project.web_url || "";
  return raw.endsWith("/") ? raw.slice(0, -1) : raw;
});
const isEmpty = computed(() => tags.value.length === 0);
const deleteBusy = computed(() => deleting.value !== "");

async function load(reset = true): Promise<void> {
  const seq = ++requestSeq;
  loading.value = true;
  error.value = "";
  try {
    const result = await gitlabApi.tags(
      props.project.path_with_namespace,
      props.search,
      reset ? 1 : page.value,
      PAGE_SIZE,
    );
    if (seq !== requestSeq) return;
    tags.value = reset ? result.items : [...tags.value, ...result.items];
    page.value = (result.page || 1) + 1;
    hasMore.value = result.has_more;
  } catch (err) {
    if (seq !== requestSeq) return;
    error.value = describeError(err);
  } finally {
    if (seq === requestSeq) loading.value = false;
  }
}

/** 搜索只写路由，翻页与刷新都以路由参数为准。 */
function applySearch(): void {
  const next = keyword.value.trim();
  if (next !== props.search) emit("update:search", next);
}

function submitSearch(): void {
  window.clearTimeout(searchTimer);
  applySearch();
}

function shortSha(tag: Tag): string {
  return tag.commit?.short_id || tag.commit?.id?.slice(0, 8) || "";
}

function committedAt(tag: Tag): string {
  return tag.commit?.committed_date ?? "";
}

async function copyName(name: string): Promise<void> {
  if (!(await copyText(name))) return;
  copied.value = name;
  window.clearTimeout(copiedTimer);
  copiedTimer = window.setTimeout(() => {
    if (copied.value === name) copied.value = "";
  }, COPIED_MS);
}

function tagUrl(tag: Tag): string {
  return webUrl.value + "/-/tags/" + encodeURIComponent(tag.name);
}

function askDelete(tag: Tag): void {
  if (props.readOnly) return;
  deleteTarget.value = tag;
}

async function confirmDelete(): Promise<void> {
  const target = deleteTarget.value;
  if (!target || deleting.value) return;
  deleting.value = target.name;
  error.value = "";
  try {
    await gitlabApi.deleteTag(props.project.path_with_namespace, target.name);
    deleteTarget.value = null;
    toast.value = t("deleteTagDone", { name: target.name });
    window.clearTimeout(toastTimer);
    toastTimer = window.setTimeout(() => {
      toast.value = "";
    }, TOAST_MS);
    await load(true);
  } catch (err) {
    error.value = describeError(err);
    deleteTarget.value = null;
  } finally {
    deleting.value = "";
  }
}

watch(
  () => props.project.path_with_namespace,
  () => {
    keyword.value = "";
    void load(true);
  },
);

/** 路由参数变化（返回、面包屑、搜索）时按新条件重拉第一页。 */
watch(
  () => props.search,
  (value) => {
    if (value !== keyword.value.trim()) keyword.value = value;
    void load(true);
  },
);

watch(keyword, () => {
  window.clearTimeout(searchTimer);
  searchTimer = window.setTimeout(applySearch, SEARCH_DEBOUNCE_MS);
});

onMounted(() => void load(true));

onBeforeUnmount(() => {
  window.clearTimeout(copiedTimer);
  window.clearTimeout(searchTimer);
  window.clearTimeout(toastTimer);
});
</script>

<template>
  <section class="page gl-tags">
    <div class="gl-tags-head">
      <h1 class="gl-tags-title">{{ t("tagsPage") }}</h1>
      <span class="grow"></span>

      <form class="gl-tags-filter" @submit.prevent="submitSearch">
        <input
          v-model="keyword"
          class="input"
          type="search"
          :placeholder="t('tagsFilter')"
          :aria-label="t('tagsFilter')"
        />
        <button class="gl-icon-btn" type="submit" :title="t('tagsSearch')" :aria-label="t('tagsSearch')">
          <Icon name="search" :size="14" />
        </button>
      </form>

      <button
        v-if="!readOnly"
        class="btn primary"
        type="button"
        :title="t('tagNewHint')"
        @click="emit('new-tag')"
      >
        {{ t("tagNew") }}
      </button>
      <button v-else class="btn primary" type="button" disabled :title="t('readOnlyActionHint')">
        {{ t("tagNew") }}
      </button>
    </div>

    <div v-if="toast" class="gl-tags-toast">{{ toast }}</div>

    <div v-if="error" class="error-banner">
      <span class="grow">{{ error }}</span>
      <button class="btn ghost" type="button" @click="load(true)">{{ t("retry") }}</button>
    </div>

    <div class="card">
      <div v-if="loading && !tags.length" class="loading">{{ t("loading") }}</div>
      <div v-else-if="isEmpty" class="empty gl-tags-empty">
        <span>{{ search ? t("noSearchResults") : t("tagsEmpty") }}</span>
        <button v-if="!readOnly" class="btn primary" type="button" @click="emit('new-tag')">
          {{ t("tagNew") }}
        </button>
      </div>
      <div v-else class="list">
        <div v-for="tag in tags" :key="tag.name" class="list-item gl-tag-row">
          <Icon class="gl-tag-icon" name="tag" :size="15" />

          <div class="grow">
            <div class="title gl-tag-line">
              <button
                class="mono gl-tag-name"
                type="button"
                :title="t('tagOpenDetail')"
                @click="emit('open-tag', tag.name)"
              >
                {{ tag.name }}
              </button>
            </div>
            <div class="sub gl-tag-meta">
              <span v-if="shortSha(tag)" class="mono small">{{ shortSha(tag) }}</span>
              <span v-if="committedAt(tag)" class="muted">
                · {{ relativeTime(committedAt(tag), locale) }}
              </span>
              <span v-if="tag.message" class="gl-tag-message" :title="tag.message">
                {{ tag.message }}
              </span>
            </div>
          </div>

          <div class="right gl-tag-actions">
            <button
              class="gl-icon-btn"
              type="button"
              :title="copied === tag.name ? t('copied') : t('tagCopyName')"
              :aria-label="t('tagCopyName')"
              @click="copyName(tag.name)"
            >
              {{ copied === tag.name ? t("copied") : t("copy") }}
            </button>
            <a
              class="gl-icon-btn"
              :href="tagUrl(tag)"
              target="_blank"
              rel="noreferrer"
              :title="t('tagOpen')"
              :aria-label="t('tagOpen')"
            >
              <Icon name="external" :size="14" />
            </a>
            <button
              class="gl-icon-btn danger"
              type="button"
              :disabled="readOnly || deleting === tag.name"
              :title="readOnly ? t('deleteTagReadOnly') : t('deleteTag')"
              :aria-label="t('deleteTag')"
              @click="askDelete(tag)"
            >
              <Icon name="trash" :size="14" />
            </button>
          </div>
        </div>
      </div>

      <div v-if="hasMore" class="footer-note">
        <button class="btn" type="button" :disabled="loading" @click="load(false)">
          {{ t("loadMore") }}
        </button>
      </div>
    </div>

    <ConfirmAction
      v-if="deleteTarget"
      :title="t('deleteTagConfirmTitle')"
      :detail="t('deleteTagConfirm', { name: deleteTarget.name })"
      :confirm-label="t('deleteTag')"
      :busy="deleteBusy"
      @confirm="confirmDelete"
      @cancel="deleteTarget = null"
    />
  </section>
</template>

<style scoped>
.gl-tags-head {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.gl-tags-head .grow {
  flex: 1;
}

.gl-tags-title {
  margin: 0;
  font-size: 20px;
}

.gl-tags-filter {
  display: flex;
  align-items: center;
  gap: 4px;
}

.gl-tags-filter .input {
  width: 220px;
}

.gl-tags-toast {
  margin: 0;
  font-size: 13px;
  color: var(--muted);
}

.gl-tags-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
}

.gl-tag-row:hover {
  background: transparent;
}

.gl-tag-icon {
  opacity: 0.7;
}

.gl-tag-line {
  display: flex;
  align-items: center;
  gap: 8px;
}

.gl-tag-name {
  padding: 0;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  cursor: pointer;
}

.gl-tag-name:hover {
  text-decoration: underline;
}

.gl-tag-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.gl-tag-message {
  max-width: 420px;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.gl-tag-actions {
  display: flex;
  align-items: center;
  gap: 4px;
}

.gl-tag-actions .danger:hover:not(:disabled) {
  color: var(--danger);
}
</style>

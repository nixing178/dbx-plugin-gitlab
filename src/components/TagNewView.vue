<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { describeError, gitlabApi } from "../api";
import { t, type MessageKey } from "../i18n";
import { validateBranchName } from "../lib/branchName";
import type { GitLabProject } from "../types";
import GitRefSelect from "./GitRefSelect.vue";

const props = withDefaults(defineProps<{ project: GitLabProject; readOnly?: boolean }>(), {
  readOnly: true,
});
const emit = defineEmits<{ created: [name: string]; cancel: [] }>();

const name = ref("");
const refName = ref(props.project.default_branch || "main");
const message = ref("");
const busy = ref(false);
const error = ref("");
const nameInput = ref<HTMLInputElement | null>(null);

/** 标签名与分支名同受 Git ref 规则约束，复用同一套前端校验。 */
const nameError = computed(() => validateBranchName(name.value));
const nameErrorText = computed(() => {
  if (!name.value.trim()) return "";
  const key: MessageKey | null =
    nameError.value === "whitespace"
      ? "tagNameWhitespace"
      : nameError.value === "invalid"
        ? "tagNameInvalid"
        : null;
  return key ? t(key) : "";
});
const canSubmit = computed(
  () => !props.readOnly && !busy.value && nameError.value === null && refName.value.trim() !== "",
);

/** 按钮不再因为条件不满足而静默禁用：给出具体原因，避免“点了没反应”。 */
const blockedReason = computed(() => {
  if (props.readOnly) return t("tagNewReadOnly");
  if (nameError.value === "whitespace") return t("tagNameWhitespace");
  if (nameError.value === "invalid") return t("tagNameInvalid");
  if (refName.value.trim() === "") return t("tagNewNeedRef");
  return "";
});

async function submit(): Promise<void> {
  if (!canSubmit.value) return;
  if (blockedReason.value) { error.value = blockedReason.value; return; }
  busy.value = true;
  error.value = "";
  try {
    const tag = await gitlabApi.createTag(
      props.project.path_with_namespace,
      name.value.trim(),
      refName.value.trim(),
      message.value.trim(),
    );
    emit("created", tag.name);
  } catch (err) {
    error.value = describeError(err);
  } finally {
    busy.value = false;
  }
}

onMounted(() => nameInput.value?.focus());
</script>

<template>
  <section class="page gl-tag-new">
    <h1 class="gl-tag-new-title">{{ t("tagNew") }}</h1>

    <p v-if="readOnly" class="gl-inline-warn">{{ t("tagNewReadOnly") }}</p>

    <div v-if="error" class="error-banner">
      <span class="grow">{{ error }}</span>
    </div>

    <div class="card gl-tag-new-form">
      <div class="card-body gl-new-mr-field">
        <label for="tag-new-name">{{ t("tagName") }}</label>
        <input
          id="tag-new-name"
          ref="nameInput"
          v-model="name"
          class="input mono"
          type="text"
          autocomplete="off"
          spellcheck="false"
          :placeholder="t('tagNamePlaceholder')"
          :disabled="readOnly || busy"
        />
        <p v-if="nameErrorText" class="error-text">{{ nameErrorText }}</p>
      </div>

      <div class="card-body gl-new-mr-field">
        <label>{{ t("tagRef") }}</label>
        <GitRefSelect
          v-model="refName"
          :project-id="project.path_with_namespace"
          :clearable="false"
          :disabled="readOnly || busy"
        />
        <p class="hint">{{ t("tagRefHint") }}</p>
      </div>

      <div class="card-body gl-new-mr-field">
        <label for="tag-new-message">{{ t("tagMessage") }}</label>
        <textarea
          id="tag-new-message"
          v-model="message"
          class="input gl-tag-new-message"
          rows="3"
          :placeholder="t('tagMessagePlaceholder')"
          :disabled="readOnly || busy"
        ></textarea>
      </div>

      <div class="gl-tag-new-actions">
        <button class="btn primary" type="button" :disabled="busy" @click="submit">
          {{ busy ? t("tagCreating") : t("tagNewSubmit") }}
        </button>
        <button class="btn" type="button" :disabled="busy" @click="emit('cancel')">
          {{ t("cancel") }}
        </button>
      </div>
      <p v-if="blockedReason" class="hint error-text gl-tag-new-blocked">{{ blockedReason }}</p>
    </div>
  </section>
</template>

<style scoped>
.gl-tag-new-title {
  margin: 0;
  font-size: 20px;
}

.gl-tag-new-form {
  max-width: 660px;
  /* .card 默认 overflow:hidden 会把「创建自」下拉裁在卡片边缘。 */
  overflow: visible;
}

.gl-tag-new-form .card-body + .card-body {
  border-top: 1px solid var(--border);
}

.gl-tag-new-message {
  width: 100%;
  min-height: 72px;
  resize: vertical;
  font-family: inherit;
}

.gl-tag-new-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 14px 14px;
}
</style>

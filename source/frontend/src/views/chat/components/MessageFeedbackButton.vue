<template>
  <div class="message-feedback">
    <!-- Single native (light) tooltip only. A TDesign t-tooltip here would add a
         second, dark bubble on top of the OS one; the toolbar asks for one light
         hint, so we keep just the native title. -->
    <t-button
      size="small"
      shape="round"
      :variant="rating === 1 ? 'base' : 'outline'"
      :theme="rating === 1 ? 'success' : 'default'"
      :class="{ 'is-feedback-active-helpful': rating === 1 }"
      :disabled="saving"
      :title="rating === 1 ? t('chat.feedback.helpfulActive') : t('chat.feedback.helpful')"
      :aria-label="rating === 1 ? t('chat.feedback.helpfulActive') : t('chat.feedback.helpful')"
      :aria-pressed="rating === 1"
      @click.stop="onHelpful"
    >
      <ChatActionIcon name="thumb-up" />
    </t-button>

    <!-- Already unhelpful: a second click withdraws, so no popup trigger here.
         Not yet unhelpful: same popup pattern as ChatRequestInfoButton (the
         trigger carries no click handler; t-popup owns the open/close). -->
    <t-button
      v-if="rating === -1"
      size="small"
      shape="round"
      variant="base"
      theme="danger"
      class="is-feedback-active-unhelpful"
      :disabled="saving"
      :title="t('chat.feedback.unhelpfulActive')"
      :aria-label="t('chat.feedback.unhelpfulActive')"
      :aria-pressed="true"
      @click.stop="onWithdraw"
    >
      <ChatActionIcon name="thumb-down" />
    </t-button>
    <!-- Not yet unhelpful: an inline, fully-controlled popover. A teleported
         t-popup here closed itself on the opening click (the flash users saw),
         so the card lives in the toolbar wrapper and we own open/close. -->
    <div v-else ref="anchorRef" class="chat-feedback-anchor">
      <t-button
        size="small"
        shape="round"
        variant="outline"
        theme="default"
        :title="t('chat.feedback.unhelpful')"
        :aria-label="t('chat.feedback.unhelpful')"
        :aria-pressed="false"
        @click.stop="openPanel"
      >
        <ChatActionIcon name="thumb-down" />
      </t-button>
      <div v-if="panelVisible" class="chat-feedback-card" @click.stop @mousedown.stop>
        <div class="chat-feedback-card__title">{{ t('chat.feedback.panelTitle') }}</div>
        <div class="chat-feedback-card__hint">{{ t('chat.feedback.panelHint') }}</div>

        <div class="chat-feedback-card__reasons">
          <t-check-tag
            v-for="reason in FEEDBACK_REASONS"
            :key="reason"
            :checked="draftReasons.includes(reason)"
            @change="(checked: boolean) => toggleDraftReason(reason, checked)"
          >
            {{ t(`chat.feedback.reasons.${reason}`) }}
          </t-check-tag>
        </div>

        <t-textarea
          v-model="draftComment"
          class="chat-feedback-card__comment"
          :placeholder="t('chat.feedback.commentPlaceholder')"
          :maxlength="1000"
          :autosize="{ minRows: 2, maxRows: 4 }"
        />

        <div class="chat-feedback-card__actions">
          <t-button
            v-if="rating !== 0"
            size="small"
            variant="text"
            theme="default"
            :disabled="saving"
            @click="onWithdraw"
          >
            {{ t('chat.feedback.withdraw') }}
          </t-button>
          <span class="chat-feedback-card__spacer" />
          <t-button size="small" variant="outline" @click="panelVisible = false">
            {{ t('chat.feedback.cancel') }}
          </t-button>
          <t-button size="small" theme="primary" :loading="saving" @click="submitUnhelpful">
            {{ t('chat.feedback.submit') }}
          </t-button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { MessagePlugin } from 'tdesign-vue-next';
import ChatActionIcon from '@/components/ChatActionIcon.vue';
import {
  FEEDBACK_REASONS,
  getMessageFeedback,
  submitMessageFeedback,
  withdrawMessageFeedback,
  type FeedbackRating,
  type FeedbackReason,
} from '@/api/message-feedback';

const props = defineProps<{
  messageId: string;
}>();

const { t } = useI18n();

// 0 means "not rated yet". Kept separate from the API type so the template can
// ask `rating === 1` without null checks.
const rating = ref<0 | FeedbackRating>(0);
const reasons = ref<FeedbackReason[]>([]);
const comment = ref('');
const saving = ref(false);
const panelVisible = ref(false);
const draftReasons = ref<FeedbackReason[]>([]);
const draftComment = ref('');

// Restore the verdict when a stored conversation is reopened. Each assistant
// message owns one component, so this is one lightweight GET per rendered
// answer; a batch endpoint can replace it if transcripts ever get long.
async function loadExisting() {
  if (!props.messageId) return;
  try {
    const res: any = await getMessageFeedback(props.messageId);
    // request.ts unwraps the HTTP body, so res.data is the record itself.
    const record = res?.data ?? null;
    if (record && (record.rating === 1 || record.rating === -1)) {
      rating.value = record.rating;
      reasons.value = (record.reasons || []) as FeedbackReason[];
      comment.value = record.comment || '';
    } else {
      rating.value = 0;
      reasons.value = [];
      comment.value = '';
    }
  } catch {
    // A failed restore must not block the toolbar: showing "unrated" is
    // recoverable (the user can click again), an error toast is not.
    rating.value = 0;
  }
}

watch(
  () => props.messageId,
  () => {
    panelVisible.value = false;
    void loadExisting();
  },
  { immediate: true }
);

// Thumbs up applies immediately: one click, one row, matching the optimism of
// useResourcePins. Clicking it again withdraws the verdict.
async function onHelpful() {
  if (!props.messageId || saving.value) return;
  if (rating.value === 1) {
    await persist(0, [], '');
    return;
  }
  await persist(1, [], '');
}

// The card is inline (not teleported), so we own its lifecycle: open seeds the
// drafts, and a document mousedown outside the anchor closes it. Keeping the
// card inside the toolbar wrapper also means hovering it keeps the toolbar
// revealed, so the panel never vanishes mid-interaction.
const anchorRef = ref<HTMLElement | null>(null);

function openPanel() {
  draftReasons.value = [...reasons.value];
  draftComment.value = comment.value;
  panelVisible.value = true;
}

function onDocMouseDown(e: MouseEvent) {
  if (!panelVisible.value) return;
  const anchor = anchorRef.value;
  if (anchor && e.target instanceof Node && anchor.contains(e.target)) return;
  panelVisible.value = false;
}

onMounted(() => document.addEventListener('mousedown', onDocMouseDown));
onBeforeUnmount(() => document.removeEventListener('mousedown', onDocMouseDown));

function toggleDraftReason(reason: FeedbackReason, checked: boolean) {
  if (checked) {
    if (!draftReasons.value.includes(reason)) draftReasons.value.push(reason);
  } else {
    draftReasons.value = draftReasons.value.filter((r) => r !== reason);
  }
}

async function submitUnhelpful() {
  if (draftReasons.value.length === 0) {
    MessagePlugin.warning(t('chat.feedback.reasonRequired'));
    return;
  }
  const ok = await persist(-1, [...draftReasons.value], draftComment.value);
  if (ok) panelVisible.value = false;
}

async function onWithdraw() {
  const ok = await persist(0, [], '');
  if (ok) panelVisible.value = false;
}

// persist is the single write path: it snapshots the previous state, applies
// the new one optimistically, and rolls back on failure — the same
// update-then-revert shape as useResourcePins.
async function persist(
  next: 0 | FeedbackRating,
  nextReasons: FeedbackReason[],
  nextComment: string
): Promise<boolean> {
  const prev = { rating: rating.value, reasons: reasons.value, comment: comment.value };
  rating.value = next;
  reasons.value = next === -1 ? nextReasons : [];
  comment.value = next === 0 ? '' : nextComment;
  saving.value = true;
  try {
    if (next === 0) {
      await withdrawMessageFeedback(props.messageId);
      MessagePlugin.success(t('chat.feedback.removed'));
    } else {
      await submitMessageFeedback({
        message_id: props.messageId,
        rating: next,
        reasons: next === -1 ? nextReasons : [],
        comment: nextComment,
      });
      MessagePlugin.success(t('chat.feedback.submitted'));
    }
    return true;
  } catch (err) {
    rating.value = prev.rating;
    reasons.value = prev.reasons;
    comment.value = prev.comment;
    console.warn('[message-feedback] write failed; reverted:', err);
    MessagePlugin.error(t('chat.feedback.submitFailed'));
    return false;
  } finally {
    saving.value = false;
  }
}
</script>

<style scoped>
.message-feedback {
  display: inline-flex;
  align-items: center;
}

.chat-feedback-anchor {
  position: relative;
  display: inline-flex;
  align-items: center;
}

.chat-feedback-card {
  position: absolute;
  bottom: calc(100% + 8px);
  left: 0;
  z-index: 1200;
  width: 320px;
  padding: 12px 14px;
  display: flex;
  flex-direction: column;
  gap: 8px;
  /* Explicit light surface + elevation, matching other toolbar popovers. */
  background: var(--td-bg-color-container, #fff);
  border-radius: var(--td-radius-medium, 6px);
  box-shadow: var(--td-shadow-2, 0 3px 14px 2px rgba(0, 0, 0, 0.05), 0 8px 10px 1px rgba(0, 0, 0, 0.06), 0 5px 5px -3px rgba(0, 0, 0, 0.1));
}

.chat-feedback-card__title {
  font-size: 14px;
  font-weight: 600;
  color: var(--td-text-color-primary, #1f2329);
}

.chat-feedback-card__hint {
  font-size: 12px;
  color: var(--td-text-color-secondary, #646a73);
}

.chat-feedback-card__reasons {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.chat-feedback-card__comment {
  width: 100%;
}

.chat-feedback-card__actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.chat-feedback-card__spacer {
  flex: 1;
}
</style>

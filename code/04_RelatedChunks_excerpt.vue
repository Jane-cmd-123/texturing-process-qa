<!--
  代码摘录：前端引用溯源组件 RelatedChunks（vue3 + TDesign）
  源文件：knowledge/frontend/src/views/chat/components/tool-results/RelatedChunks.vue
  说明：基于 Tencent WeKnora（MIT）二次开发；此处为节选（省略部分样式），
        展示“检索命中分块 → 点击气泡查看原文片段 → 定位引用”的交互结构。
-->
<template>
  <div class="related-chunks">
    <div v-if="data.chunks && data.chunks.length > 0" class="chunks-list">
      <div
        v-for="chunk in data.chunks"
        :key="chunk.chunk_id"
        class="result-item"
      >
        <!-- 每个命中分块一个 Popup：点击后弹出原文内容 -->
        <t-popup
          :overlayClassName="`chunk-popup-${chunk.chunk_id}`"
          placement="bottom-left"
          width="400"
          :showArrow="false"
          trigger="click"
          destroy-on-close
        >
          <template #content>
            <ContentPopup
              :content="chunk.content"
              :chunk-id="chunk.chunk_id"
            />
          </template>
          <div class="result-header">
            <div class="result-title">
              <!-- 分块序号 + 在原文档中的位置，便于用户核对出处 -->
              <span class="chunk-index">{{ $t('chat.chunkIndexLabel', { index: chunk.index }) }}</span>
              <span class="chunk-position">{{ $t('chat.chunkPositionLabel', { position: chunk.chunk_index }) }}</span>
            </div>
          </div>
        </t-popup>
      </div>
    </div>

    <div v-else class="empty-state">
      {{ $t('chat.noRelatedChunks') }}
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed } from 'vue';
import type { RelatedChunksData } from '@/types/tool-results';
import ContentPopup from './ContentPopup.vue';

// 父组件（工具结果卡片）传入检索到的分块列表
const props = defineProps<{
  data: RelatedChunksData;
}>();
</script>

<style lang="less" scoped>
@import './tool-results.less';

.related-chunks {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 0 0 0 12px;
}

.chunks-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.result-header {
  padding: 4px 0;
  cursor: pointer;
  user-select: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  transition: color 0.25s cubic-bezier(0.4, 0, 0.2, 1);

  &:hover {
    color: var(--td-brand-color);
  }
}

.result-title {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: 1;
  min-width: 0;
  font-size: var(--app-text-sm);
}

.chunk-index {
  font-size: var(--app-text-sm);
  color: var(--td-text-color-primary);
  font-weight: 600;
  flex-shrink: 0;
}

.chunk-position {
  font-size: var(--app-text-xs);
  color: var(--td-text-color-placeholder);
}

// 气泡浮层：限制宽高并允许滚动，长分块不撑破页面
:deep([class*="chunk-popup-"]) {
  .t-popup__content {
    max-height: 400px;
    max-width: 500px;
    overflow-y: auto;
    overflow-x: hidden;
    padding: 0;
    border-radius: var(--app-radius-sm);
    box-shadow: var(--td-shadow-3);
    word-wrap: break-word;
    word-break: break-word;
  }
}
</style>
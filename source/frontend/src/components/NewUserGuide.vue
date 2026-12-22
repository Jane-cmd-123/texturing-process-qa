<template>
  <SpotlightGuide v-model:active="active" :steps="steps" step-i18n-prefix="newUserGuide.steps"
    labels-prefix="newUserGuide" @finish="onFinish" />
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import SpotlightGuide from '@/components/SpotlightGuide.vue'
import {
  GLOBAL_USER_GUIDE_KEY,
  OPEN_NEW_USER_GUIDE_EVENT,
  isGlobalUserGuideDone,
} from '@/config/contextualGuides'
import { useUIStore } from '@/stores/ui'
import { useMobileViewport } from '@/composables/useMobileViewport'
import type { SpotlightGuideStep } from '@/types/spotlightGuide'

const uiStore = useUIStore()
const { isMobile } = useMobileViewport()
const active = ref(false)
let openTimer: ReturnType<typeof setTimeout> | null = null

// 桌面端：高亮侧栏里当前系统中实际存在的入口；agents / automations 在部署能力或权限不满足时自动跳过。
// 不再保留旧版「智能助手」步骤——当前系统已隐藏悬浮助手入口，相应文案与锚点一并移除。
const desktopSteps = computed<SpotlightGuideStep[]>(() => [
  { key: 'welcome' },
  {
    key: 'knowledge',
    target: '[data-guide="nav-knowledge-bases"]',
    placement: 'right',
    before: () => uiStore.expandSidebar(),
  },
  {
    key: 'chat',
    target: '[data-guide="nav-creatChat"]',
    placement: 'right',
    before: () => uiStore.expandSidebar(),
  },
  {
    key: 'agents',
    target: '[data-guide="nav-agents"]',
    placement: 'right',
    optional: true,
    before: () => uiStore.expandSidebar(),
  },
  {
    key: 'automations',
    target: '[data-guide="nav-automations"]',
    placement: 'right',
    optional: true,
    before: () => uiStore.expandSidebar(),
  },
  {
    key: 'settings',
    target: '[data-guide="nav-settings"]',
    placement: 'right',
    before: () => uiStore.expandSidebar(),
  },
  { key: 'done' },
])

// 移动端侧栏在抽屉里，不强行走迷宫；用居中的精简卡片讲清核心路径即可。
const mobileSteps = computed<SpotlightGuideStep[]>(() => [
  { key: 'welcome' },
  { key: 'knowledge' },
  { key: 'chat' },
  { key: 'done' },
])

const steps = computed(() => (isMobile.value ? mobileSteps.value : desktopSteps.value))

const clearOpenTimer = () => {
  if (openTimer) {
    clearTimeout(openTimer)
    openTimer = null
  }
}

const onFinish = () => {
  localStorage.setItem(GLOBAL_USER_GUIDE_KEY, '1')
}

const handleOpenEvent = () => {
  clearOpenTimer()
  if (active.value) return
  uiStore.closeSettings()
  uiStore.closeMobileMenu()
  active.value = true
}

const scheduleAutoGuide = () => {
  clearOpenTimer()
  if (active.value || isGlobalUserGuideDone()) return
  if (uiStore.showSettingsModal) return

  openTimer = setTimeout(() => {
    openTimer = null
    if (active.value || isGlobalUserGuideDone() || uiStore.showSettingsModal) return
    active.value = true
  }, 700)
}

watch(
  () => uiStore.showSettingsModal,
  (open) => {
    if (!open) scheduleAutoGuide()
  },
)

onMounted(() => {
  window.addEventListener(OPEN_NEW_USER_GUIDE_EVENT, handleOpenEvent)
  scheduleAutoGuide()
})

onBeforeUnmount(() => {
  clearOpenTimer()
  window.removeEventListener(OPEN_NEW_USER_GUIDE_EVENT, handleOpenEvent)
})
</script>
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test, { type TestContext } from 'node:test'
import { reactive, ref } from 'vue'
import { fixture, flush } from '../test-utils/vueFixture.ts'

const DESKTOP_STEP_KEYS = ['welcome', 'knowledge', 'chat', 'agents', 'automations', 'settings', 'done']
const MOBILE_STEP_KEYS = ['welcome', 'knowledge', 'chat', 'done']

function setup(t: TestContext, options: {
  newUser?: boolean
  settings?: boolean
  mobile?: boolean
} = {}) {
  const saved = new Map<string, string>()
  const f = fixture(t, {
    getItem: key => saved.get(key) ?? null,
    setItem: (key, value) => { saved.set(key, value) },
    removeItem: key => { saved.delete(key) },
  })
  const guides = f.evaluate(readFileSync(new URL('../config/contextualGuides.ts', import.meta.url), 'utf8'), {})
  if (!options.newUser) saved.set(guides.GLOBAL_USER_GUIDE_KEY, '1')
  const ui = reactive({
    showSettingsModal: options.settings ?? false,
    mobileMenuOpen: false,
    sidebarCollapsed: false,
    expandSidebar() { this.sidebarCollapsed = false },
    openSettings() { this.showSettingsModal = true },
    closeSettings() { this.showSettingsModal = false },
    closeMobileMenu() { this.mobileMenuOpen = false },
  })
  const viewport = { isMobile: ref(options.mobile ?? false) }
  const dependencies = {
    '@/config/contextualGuides': guides,
    '@/stores/ui': { useUIStore: () => ui },
    '@/composables/useMobileViewport': { useMobileViewport: () => viewport },
  }
  const mount = () => f.component(new URL('./NewUserGuide.vue', import.meta.url), dependencies)
  return { ...f, mount, ui, guides, saved, dependencies }
}

test('first visit shows the adapted full tour and page tours wait until it is done', async t => {
  const f = setup(t, { newUser: true })
  const { vm } = f.mount()
  const page = f.component(new URL('./ContextualGuide.vue', import.meta.url), f.dependencies, {
    tour: 'kbList', when: true,
  })
  assert.equal(f.guides.isGlobalUserGuideDone(), false)
  t.mock.timers.tick(700)
  await flush()
  assert.equal(vm.active, true)
  assert.deepEqual(Array.from(vm.steps, (step: any) => step.key), DESKTOP_STEP_KEYS)
  assert.equal(vm.steps[1].target, '[data-guide="nav-knowledge-bases"]')
  assert.equal(vm.steps[2].target, '[data-guide="nav-creatChat"]')
  assert.equal(vm.steps[3].optional, true)
  assert.equal(vm.steps[5].target, '[data-guide="nav-settings"]')
  assert.equal(page.vm.active, false, 'page tour must not stack above the global tour')

  vm.onFinish()
  vm.active = false
  await flush()
  assert.equal(f.guides.isGlobalUserGuideDone(), true)
  t.mock.timers.tick(400)
  await flush()
  t.mock.timers.tick(500)
  await flush()
  assert.equal(page.vm.active, true, 'the existing page tour runs after the global tour')
})

test('acknowledging the tour is remembered across remounts', async t => {
  const f = setup(t, { newUser: true })
  const first = f.mount()
  t.mock.timers.tick(700)
  first.vm.onFinish()
  first.close()
  const second = f.mount()
  t.mock.timers.tick(2000)
  await flush()
  assert.equal(second.vm.active, false)
  assert.equal(f.guides.isGlobalUserGuideDone(), true)
})

test('returning users do not get the automatic tour but can replay it from the event', async t => {
  const f = setup(t)
  const first = f.mount()
  t.mock.timers.tick(2000)
  await flush()
  assert.equal(first.vm.active, false)

  f.ui.showSettingsModal = true
  f.guides.openNewUserGuide()
  await flush()
  assert.equal(first.vm.active, true)
  assert.equal(f.ui.showSettingsModal, false, 'manual replay closes settings so sidebar anchors are visible')
  assert.deepEqual(Array.from(first.vm.steps, (step: any) => step.key), DESKTOP_STEP_KEYS)
  first.close()
})

test('auto tour waits for settings to close', async t => {
  const f = setup(t, { newUser: true, settings: true })
  const { vm } = f.mount()
  t.mock.timers.tick(2000)
  assert.equal(vm.active, false)
  f.ui.showSettingsModal = false
  await flush()
  t.mock.timers.tick(700)
  assert.equal(vm.active, true)
})

test('mobile uses a compact centered tour without sidebar highlight targets', async t => {
  const f = setup(t, { newUser: true, mobile: true })
  const { vm } = f.mount()
  t.mock.timers.tick(700)
  await flush()
  assert.equal(vm.active, true)
  assert.deepEqual(Array.from(vm.steps, (step: any) => step.key), MOBILE_STEP_KEYS)
  assert.ok(Array.from(vm.steps, (step: any) => step.target).every((target: any) => !target))
})

test('manual replay cancels a pending automatic prompt and unmount cancels timers', async t => {
  const f = setup(t, { newUser: true })
  const first = f.mount()
  f.guides.openNewUserGuide()
  assert.equal(first.vm.active, true)
  t.mock.timers.tick(1000)
  await flush()
  assert.equal(first.vm.active, true)
  first.close()

  const pending = f.mount()
  pending.close()
  t.mock.timers.tick(1000)
  assert.equal(pending.vm.active, false)
  assert.equal(f.saved.has(f.guides.GLOBAL_USER_GUIDE_KEY), false)
})

test('desktop tour anchors and the replay entry exist in the current navigation', () => {
  const menuStore = readFileSync(new URL('../stores/menu.ts', import.meta.url), 'utf8')
  const menu = readFileSync(new URL('./menu.vue', import.meta.url), 'utf8')
  const userMenu = readFileSync(new URL('./UserMenu.vue', import.meta.url), 'utf8')
  for (const path of ['knowledge-bases', 'creatChat', 'agents', 'automations', 'settings']) {
    assert.ok(menuStore.includes(`path: '${path}'`), `menu entry ${path} must exist for the tour anchor`)
  }
  assert.ok(menu.includes(':data-guide="`nav-${item.path}`"'), 'sidebar items must keep the nav-* guide anchor')
  assert.ok(userMenu.includes('openNewUserGuide'), 'avatar menu must provide a manual tour replay entry')
  assert.ok(userMenu.includes('data-guide="reopen-guide"'), 'replay entry should be independently addressable')
})
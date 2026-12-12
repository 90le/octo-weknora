import assert from 'node:assert/strict'
import test from 'node:test'
import { ref } from 'vue'
import { fixture, flush } from '../../test-utils/vueFixture.ts'

test('leaving a workspace uses the shared subpath-aware login redirect after logout', async t => {
  const f = fixture(t)
  const calls: string[] = []
  const auth = {
    currentTenantId: 7, currentTenantRole: 'member', hasRole: () => false,
    logout: () => calls.push('logout'),
  }
  let confirm: () => Promise<void>
  const { vm } = f.component(new URL('./TenantInfo.vue', import.meta.url), {
    'vue-i18n': { useI18n: () => ({ t: (key: string) => key, locale: ref('en-US') }) },
    'tdesign-vue-next': {
      MessagePlugin: { error: assert.fail, success() {} },
      DialogPlugin: { confirm: (options: { onConfirm: () => Promise<void> }) => {
        confirm = options.onConfirm
        return { destroy() {} }
      } },
    },
    '@/api/auth': { getCurrentUser: async () => ({ success: true, data: { tenant: { id: 7, name: 'Space' } } }) },
    '@/api/tenant': {},
    '@/api/tenant/members': { leaveTenant: async (id: number) => ({ success: id === 7 }) },
    '@/stores/auth': { useAuthStore: () => auth },
    '@/composables/useRoleLabel': { useRoleLabel: () => ({ formatRole: String }), useHomeTenant: () => ({ homeTenantId: ref(7) }) },
    '@/utils/tenantSwitch': {},
    '@/utils/authRefresh': { redirectToLogin: () => calls.push('login') },
  })
  await flush()
  vm.confirmLeaveTenant()
  assert.deepEqual(calls, [])
  await confirm!()
  assert.deepEqual(calls, ['logout', 'login'])
})

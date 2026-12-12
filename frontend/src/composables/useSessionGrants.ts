import { ref, watch } from 'vue'
import type { AgentGrant } from '@/api/mcp-service'

interface GrantActions {
  list: (sessionId: string) => Promise<AgentGrant[]>
  revoke: (id: string) => Promise<void>
  onLoadError: () => void
  onRevokeError: () => void
  onRevoked: () => void
}

// ChatHeader is reused across conversations. Only the currently open menu
// may render the result of its request, even after closing and reopening it.
export function useSessionGrants(activeSession: () => string | undefined, actions: GrantActions) {
  const grants = ref<AgentGrant[]>([])
  const grantsLoading = ref(false)
  const revokingId = ref('')
  let generation = 0

  watch(activeSession, async (sessionId, _, onCleanup) => {
    const current = ++generation
    onCleanup(() => { generation++ })
    grants.value = []
    grantsLoading.value = !!sessionId
    revokingId.value = ''
    if (!sessionId) return
    try {
      const rows = await actions.list(sessionId)
      if (generation === current) {
        grants.value = rows.filter(row => row.scope === 'session' && row.scope_id === sessionId)
      }
    } catch {
      if (generation === current) actions.onLoadError()
    } finally {
      if (generation === current) grantsLoading.value = false
    }
  }, { immediate: true, flush: 'sync' })

  async function revokeGrant(grant: AgentGrant) {
    if (revokingId.value || !grants.value.some(row => row.id === grant.id)) return
    const current = generation
    revokingId.value = grant.id
    try {
      await actions.revoke(grant.id)
      if (generation !== current) return
      grants.value = grants.value.filter(row => row.id !== grant.id)
      actions.onRevoked()
    } catch {
      if (generation === current) actions.onRevokeError()
    } finally {
      if (generation === current) revokingId.value = ''
    }
  }

  return { grants, grantsLoading, revokingId, revokeGrant }
}

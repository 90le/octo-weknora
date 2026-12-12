import { computed, h, type Ref } from 'vue';
import type { SidebarSessionBucket } from './sessionSidebarBuckets';
import { useOctoSidebarFilters } from './useOctoSidebarFilters';
import OctoSessionToolbar from './OctoSessionToolbar.vue';

// Each menu owns its filters. Switching channels hides the toolbar but keeps
// the search and selection for the next visit to that channel.
export function useSessionSidebarTools(key: Ref<string>, bucket: Ref<SidebarSessionBucket | undefined>) {
    const filters = useOctoSidebarFilters(key, () => bucket.value?.items ?? []);
    const octo = {
        actions: () => h(OctoSessionToolbar, { placement: 'actions', filters }),
        summary: () => h(OctoSessionToolbar, { placement: 'summary', filters }),
        filter: filters.filter,
    };
    return computed(() => filters.enabled.value ? octo : null);
}

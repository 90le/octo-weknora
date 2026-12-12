import { computed, nextTick, ref, watch, type Ref } from 'vue';
import type { SessionIMOrigin } from '../api/chat';
import type { SessionForGrouping } from './sessionGrouping';

type Row = SessionForGrouping & { im_origin?: SessionIMOrigin | null };

export function useOctoSidebarFilters(activeKey: Ref<string>, items: () => Row[]) {
    const octoSidebarQuery = ref('');
    const octoSidebarType = ref('');
    const octoSidebarScope = ref('');
    const octoSidebarUser = ref('');
    const octoSearchOpen = ref(false);
    const octoFilterOpen = ref(false);
    const octoSearchInputRef = ref<HTMLInputElement | null>(null);

    const OCTO_TYPE_LABELS: Record<string, string> = {
        direct: '私聊',
        group: '主群',
        subarea: '子区',
    };

    function options(label: (origin: SessionIMOrigin) => string | undefined) {
        return computed(() => {
            const seen = new Set<string>();
            for (const item of items()) {
                const name = item.im_origin && label(item.im_origin)?.trim();
                if (name) seen.add(name);
            }
            return Array.from(seen);
        });
    }
    const octoScopeOptions = options(origin => origin.source_name);
    const octoUserOptions = options(origin => origin.user_name || origin.user_uid);

    const hasOctoActiveFilters = computed(() =>
        Boolean(octoSidebarType.value || octoSidebarScope.value || octoSidebarUser.value)
    );

    const octoActiveChips = computed(() => {
        const chips: Array<{ key: 'type' | 'scope' | 'user'; label: string; fullLabel: string }> = [];
        if (octoSidebarType.value) {
            const lbl = OCTO_TYPE_LABELS[octoSidebarType.value] || octoSidebarType.value;
            chips.push({ key: 'type', label: lbl, fullLabel: lbl });
        }
        if (octoSidebarScope.value) {
            const parts = octoSidebarScope.value.split('/').map((s) => s.trim()).filter(Boolean);
            const shortLabel = parts.length > 1 ? parts[parts.length - 1] : octoSidebarScope.value;
            chips.push({ key: 'scope', label: shortLabel, fullLabel: octoSidebarScope.value });
        }
        if (octoSidebarUser.value) {
            chips.push({ key: 'user', label: octoSidebarUser.value, fullLabel: octoSidebarUser.value });
        }
        return chips;
    });

    const toggleOctoSearch = async () => {
        octoSearchOpen.value = !octoSearchOpen.value;
        if (octoSearchOpen.value) {
            await nextTick();
            octoSearchInputRef.value?.focus();
        } else {
            octoSidebarQuery.value = '';
        }
    };

    const resetOctoFilters = () => {
        octoSidebarType.value = '';
        octoSidebarScope.value = '';
        octoSidebarUser.value = '';
    };

    const clearOctoChip = (key: 'type' | 'scope' | 'user') => {
        if (key === 'type') octoSidebarType.value = '';
        else if (key === 'scope') octoSidebarScope.value = '';
        else if (key === 'user') octoSidebarUser.value = '';
    };

    const enabled = computed(() => activeKey.value === 'im:octo');
    watch(enabled, (isActive) => {
        if (!isActive) {
            octoFilterOpen.value = false;
        }
    });

    function filter(list: Row[]) {
        if (!enabled.value) return list;
        const tFilter = octoSidebarType.value;
        const sFilter = octoSidebarScope.value;
        const uFilter = octoSidebarUser.value;
        const kw = octoSidebarQuery.value.trim().toLowerCase();
        if (tFilter || sFilter || uFilter || kw) {
            return list.filter((item) => {
                const o = item.im_origin;
                if (tFilter && o?.chat_type !== tFilter) return false;
                if (sFilter && String(o?.source_name || '').trim() !== sFilter) return false;
                if (uFilter && String(o?.user_name || o?.user_uid || '').trim() !== uFilter) return false;
                if (kw) {
                    const hay = `${item.title || ''} ${o?.source_name || ''} ${o?.user_name || ''} ${o?.user_uid || ''}`.toLowerCase();
                    if (!hay.includes(kw)) return false;
                }
                return true;
            });
        }
        return list;
    }

    return {
        enabled, filter,
        octoSidebarQuery, octoSidebarType, octoSidebarScope,
        octoSidebarUser, octoSearchOpen, octoFilterOpen,
        octoSearchInputRef, octoScopeOptions, octoUserOptions,
        hasOctoActiveFilters, octoActiveChips, toggleOctoSearch,
        resetOctoFilters, clearOctoChip,
    };
}

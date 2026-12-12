<template>
    <div v-if="placement === 'actions'" class="octo-toolbar-actions">
        <button type="button" class="octo-icon-btn"
            :class="{ 'is-active': octoSearchOpen || Boolean(octoSidebarQuery.trim()) }"
            title="搜索群/子区、成员昵称或标题" @click="toggleOctoSearch">
            <t-icon name="search" size="14px" />
        </button>
        <t-popup v-model:visible="octoFilterOpen" trigger="click" placement="bottom-right"
            :overlay-inner-style="{ padding: '10px', width: '236px', borderRadius: '10px' }">
            <button type="button" class="octo-icon-btn"
                :class="{ 'is-active': octoFilterOpen || hasOctoActiveFilters }"
                title="按类型、群/子区或成员筛选">
                <t-icon name="filter" size="14px" />
                <span v-if="hasOctoActiveFilters" class="octo-filter-dot" aria-hidden="true" />
            </button>
            <template #content>
                <div class="octo-filter-popover" @click.stop>
                    <div class="octo-pop-section">
                        <div class="octo-pop-label">
                            <span>会话类型</span>
                            <button v-if="hasOctoActiveFilters" type="button" class="octo-pop-reset"
                                @click="resetOctoFilters">重置</button>
                        </div>
                        <div class="octo-pop-seg" role="group" aria-label="Octo 会话类型筛选">
                            <button type="button" :class="{ active: octoSidebarType === '' }"
                                @click="octoSidebarType = ''">全部</button>
                            <button type="button" :class="{ active: octoSidebarType === 'direct' }"
                                @click="octoSidebarType = 'direct'">私聊</button>
                            <button type="button" :class="{ active: octoSidebarType === 'group' }"
                                @click="octoSidebarType = 'group'">主群</button>
                            <button type="button" :class="{ active: octoSidebarType === 'subarea' }"
                                @click="octoSidebarType = 'subarea'">子区</button>
                        </div>
                    </div>
                    <div class="octo-pop-section">
                        <div class="octo-pop-label"><span>来源群 / 子区</span></div>
                        <select v-model="octoSidebarScope" class="octo-pop-select">
                            <option value="">全部群 / 子区</option>
                            <option v-for="scope in octoScopeOptions" :key="scope" :value="scope">
                                {{ scope }}
                            </option>
                        </select>
                    </div>
                    <div class="octo-pop-section">
                        <div class="octo-pop-label"><span>成员昵称</span></div>
                        <select v-model="octoSidebarUser" class="octo-pop-select">
                            <option value="">全部成员</option>
                            <option v-for="user in octoUserOptions" :key="user" :value="user">
                                {{ user }}
                            </option>
                        </select>
                    </div>
                </div>
            </template>
        </t-popup>
    </div>
    <div v-if="placement === 'summary' && (octoSearchOpen || octoActiveChips.length > 0)"
        class="octo-toolbar-sub">
        <div v-if="octoSearchOpen" class="octo-mini-search">
            <t-icon name="search" size="13px" class="octo-mini-search__icon" />
            <input ref="octoSearchInputRef" v-model="octoSidebarQuery" type="text"
                placeholder="搜群/子区、成员或标题..." />
            <button v-if="octoSidebarQuery" type="button" class="octo-mini-search__clear"
                title="清空搜索" @click="octoSidebarQuery = ''">&times;</button>
        </div>
        <div v-if="octoActiveChips.length > 0" class="octo-active-chips">
            <span v-for="chip in octoActiveChips" :key="chip.key" class="octo-chip" :title="chip.fullLabel">
                <span class="octo-chip__text">{{ chip.label }}</span>
                <button type="button" class="octo-chip__close" @click="clearOctoChip(chip.key)">&times;</button>
            </span>
        </div>
    </div>
</template>

<script setup lang="ts">
import type { useOctoSidebarFilters } from './useOctoSidebarFilters';

const props = defineProps<{
    placement: 'actions' | 'summary';
    filters: ReturnType<typeof useOctoSidebarFilters>;
}>();
const {
    octoSidebarQuery, octoSidebarType, octoSidebarScope,
    octoSidebarUser, octoSearchOpen, octoFilterOpen,
    octoSearchInputRef, octoScopeOptions, octoUserOptions,
    hasOctoActiveFilters, octoActiveChips, toggleOctoSearch,
    resetOctoFilters, clearOctoChip,
} = props.filters;
</script>

<style lang="less" scoped>
.octo-toolbar-actions {
    display: inline-flex;
    align-items: center;
    gap: 2px;
    flex-shrink: 0;
}

.octo-icon-btn {
    width: 24px;
    height: 24px;
    border: none;
    background: transparent;
    border-radius: var(--app-radius-sm);
    color: var(--td-text-color-secondary);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    cursor: pointer;
    position: relative;
    padding: 0;
    transition: background-color var(--app-motion-instant) ease, color var(--app-motion-instant) ease;

    &:hover {
        background: var(--td-bg-color-container-hover);
        color: var(--td-text-color-primary);
    }

    &.is-active {
        background: var(--td-brand-color-light);
        color: var(--td-brand-color);
    }
}

.octo-filter-dot {
    position: absolute;
    top: 3px;
    right: 3px;
    width: 5px;
    height: 5px;
    border-radius: 50%;
    background: var(--td-brand-color);
}

.octo-toolbar-sub {
    display: flex;
    flex-direction: column;
    gap: 5px;
    padding: 2px 8px 6px var(--sidebar-inset-x);
}

.octo-mini-search {
    display: flex;
    align-items: center;
    gap: 6px;
    height: 28px;
    padding: 0 8px;
    background: var(--td-bg-color-container);
    border: 1px solid var(--td-component-border);
    border-radius: 7px;
    transition: border-color var(--app-motion-fast) ease, box-shadow var(--app-motion-fast) ease;

    &:focus-within {
        border-color: var(--td-brand-color);
        box-shadow: 0 0 0 2px color-mix(in srgb, var(--td-brand-color) 14%, transparent);
    }

    &__icon {
        color: var(--td-text-color-placeholder);
        flex-shrink: 0;
    }

    input {
        flex: 1;
        min-width: 0;
        border: none;
        outline: none;
        background: transparent;
        font-size: var(--app-text-sm);
        color: var(--td-text-color-primary);

        &::placeholder {
            color: var(--td-text-color-placeholder);
        }
    }

    &__clear {
        border: none;
        background: none;
        color: var(--td-text-color-placeholder);
        cursor: pointer;
        font-size: var(--app-text-base);
        line-height: 1;
        padding: 0 2px;

        &:hover {
            color: var(--td-text-color-primary);
        }
    }
}

.octo-active-chips {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px;
}

.octo-chip {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    max-width: 100%;
    height: 20px;
    padding: 0 7px;
    border-radius: var(--app-radius-pill);
    background: var(--td-brand-color-light);
    color: var(--td-brand-color);
    font-size: var(--app-text-xs);
    font-weight: 500;

    &__text {
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        max-width: 150px;
    }

    &__close {
        border: none;
        background: none;
        color: inherit;
        cursor: pointer;
        font-size: var(--app-text-md);
        line-height: 1;
        padding: 0;
        opacity: 0.72;

        &:hover {
            opacity: 1;
        }
    }
}
</style>

<style lang="less">
.octo-filter-popover {
    display: flex;
    flex-direction: column;
    gap: 10px;
    color: var(--td-text-color-primary);

    .octo-pop-section {
        display: flex;
        flex-direction: column;
        gap: 6px;
    }

    .octo-pop-label {
        display: flex;
        align-items: center;
        justify-content: space-between;
        font-size: var(--app-text-xs);
        font-weight: 500;
        color: var(--td-text-color-placeholder);
    }

    .octo-pop-reset {
        border: none;
        background: none;
        padding: 0;
        color: var(--td-brand-color);
        font-size: var(--app-text-xs);
        cursor: pointer;

        &:hover {
            text-decoration: underline;
        }
    }

    .octo-pop-seg {
        display: grid;
        grid-template-columns: repeat(4, 1fr);
        gap: 2px;
        padding: 2px;
        border-radius: var(--app-radius-sm);
        background: var(--td-bg-color-secondarycontainer);

        button {
            border: none;
            background: transparent;
            height: 24px;
            border-radius: 5px;
            font-size: 11.5px;
            color: var(--td-text-color-secondary);
            cursor: pointer;
            transition: background-color var(--app-motion-instant) ease, color var(--app-motion-instant) ease, box-shadow var(--app-motion-instant) ease;

            &:hover {
                color: var(--td-text-color-primary);
            }

            &.active {
                background: var(--td-bg-color-container);
                color: var(--td-text-color-primary);
                font-weight: 600;
                box-shadow: 0 1px 2px rgba(15, 23, 42, 0.08);
            }
        }
    }

    .octo-pop-select {
        width: 100%;
        height: 28px;
        padding: 0 8px;
        border: 1px solid var(--td-component-border);
        border-radius: var(--app-radius-sm);
        background: var(--td-bg-color-container);
        color: var(--td-text-color-primary);
        font-size: var(--app-text-sm);
        outline: none;

        &:focus {
            border-color: var(--td-brand-color);
        }
    }
}
</style>

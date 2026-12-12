import test from 'node:test';
import assert from 'node:assert/strict';
import { nextTick, ref } from 'vue';
import { useOctoSidebarFilters } from './useOctoSidebarFilters';

const rows = [
    { id: 'a', title: 'Checklist', im_origin: { platform: 'octo', chat_type: 'subarea',
        source_name: 'Support / Docs', user_name: 'Sam', user_uid: 'User1' } },
    { id: 'b', im_origin: { platform: 'octo', chat_type: 'group', source_name: ' Support ', user_uid: 'User2' } },
    { id: 'c', im_origin: { platform: 'octo', chat_type: 'direct', user_name: 'Sam' } },
    { id: 'd' },
];

test('combines all Octo filters, retains first-seen choices and falls back to user ID', () => {
    const f = useOctoSidebarFilters(ref('im:octo'), () => rows);
    assert.deepEqual(f.octoScopeOptions.value, ['Support / Docs', 'Support']);
    assert.deepEqual(f.octoUserOptions.value, ['Sam', 'User2']);
    f.octoSidebarType.value = 'subarea';
    f.octoSidebarScope.value = 'Support / Docs';
    f.octoSidebarUser.value = 'Sam';
    assert.deepEqual(f.octoActiveChips.value.map(chip => chip.label), ['子区', 'Docs', 'Sam']);
    for (const term of [' USER1 ', 'check', 'sam', 'docs']) {
        f.octoSidebarQuery.value = term;
        assert.deepEqual(f.filter(rows), [rows[0]]);
    }
    f.octoSidebarQuery.value = 'user2';
    assert.deepEqual(f.filter(rows), []);
    f.resetOctoFilters();
    assert.deepEqual(f.filter(rows), [rows[1]]);
    f.octoSidebarUser.value = 'User2';
    assert.deepEqual(f.filter(rows), [rows[1]]);
    f.clearOctoChip('user');
    assert.equal(f.hasOctoActiveFilters.value, false);
});

test('leaving Octo closes the popup, other channels and other menus remain unfiltered', async () => {
    const key = ref('im:octo');
    const f = useOctoSidebarFilters(key, () => rows);
    f.octoFilterOpen.value = true;
    f.octoSidebarType.value = 'group';
    assert.equal(useOctoSidebarFilters(key, () => rows).filter(rows), rows);
    for (const other of ['web', 'embed', 'im:other']) {
        key.value = other;
        await nextTick();
        assert.equal(f.enabled.value, false);
        assert.equal(f.octoFilterOpen.value, false);
        assert.equal(f.filter(rows), rows);
    }
    key.value = 'im:octo';
    assert.deepEqual(f.filter(rows), [rows[1]]);
});

test('search focuses the mounted input and clears only its query when hidden', async () => {
    const f = useOctoSidebarFilters(ref('im:octo'), () => rows);
    let focused = false;
    f.octoSearchInputRef.value = { focus: () => { focused = true; } } as HTMLInputElement;
    await f.toggleOctoSearch();
    assert.ok(focused);
    f.octoSidebarQuery.value = 'Sam';
    f.octoSidebarType.value = 'direct';
    await f.toggleOctoSearch();
    assert.equal(f.octoSidebarQuery.value, '');
    assert.deepEqual(f.filter(rows), [rows[2]]);
});

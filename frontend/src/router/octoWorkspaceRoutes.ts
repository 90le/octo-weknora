import type { RouteRecordRaw } from 'vue-router'

const workspace = () => import('../views/integrations/OctoWorkspace.vue')
const issues = () => import('../views/integrations/OctoIssuesPage.vue')

const base = { requiresInit: true, requiresAuth: true, knowledgeOperations: true }
const admin = { ...base, requiresWorkspaceAdmin: true }
const channel = { ...admin, requiredCapability: 'integrations.im' as const }

// These are platform children. The shared router enforces their access metadata
// and owns the settings outlet, including redirects for existing bookmarks.
export const octoWorkspaceRoutes: RouteRecordRaw[] = [
  { path: 'channels', name: 'knowledgeChannels', component: workspace, meta: { ...channel } },
  { path: 'channels/octo', name: 'octoGroups', component: workspace, meta: { ...channel } },
  { path: 'issues', name: 'knowledgeIssues', component: issues, meta: { ...admin } },
  { path: 'issues/overview', name: 'knowledgeOperations', component: issues, meta: { ...admin } },
  { path: 'issues/quality', name: 'knowledgeQuality', component: issues, meta: { ...admin } },
  { path: 'issues/reports', name: 'knowledgeReports', component: issues, meta: { ...admin } },
  { path: 'issues/:issueId', name: 'knowledgeIssueDetail', component: issues, meta: { ...admin } },
  {
    path: 'knowledge-bases/:kbId/contacts',
    name: 'knowledgeContacts',
    component: () => import('../views/integrations/KnowledgeContactsPage.vue'),
    meta: { ...admin },
  },
  {
    path: 'storage-spaces',
    name: 'storageSpaces',
    component: () => import('../views/storage-spaces/StorageSpacesPage.vue'),
    meta: { ...base, requiresSystemAdmin: true },
  },
]

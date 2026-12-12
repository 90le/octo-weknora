package credential

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/utils"
)

func TestVaultOnlyStoresEncryptedLabels(t *testing.T) {
	v, db := newTestVault(t)
	ctx := context.Background()
	in := LoginInput{Site: "Accounts.example.com", Username: "  demo-label  ", Domains: []string{"sso.example.com"}}
	item, err := v.Create(ctx, alice, in)
	require.NoError(t, err)
	require.Equal(t, "accounts.example.com", item.Title)
	require.Equal(t, "demo-label", item.Username)
	require.Empty(t, item.SecretCiphertext)
	var raw types.CredentialVaultItem
	require.NoError(t, db.First(&raw, "id = ?", item.ID).Error)
	require.True(t, strings.HasPrefix(raw.SecretCiphertext, utils.EncPrefix))
	requireNoSecret(t, "demo-label", raw.Username, raw.SecretCiphertext)
	_, err = v.Create(ctx, alice, in)
	require.Equal(t, http.StatusConflict, httpStatus(t, err))
	all, err := v.List(ctx, alice, "accounts.example.com")
	require.NoError(t, err)
	require.Len(t, all, 1)
	require.Empty(t, all[0].SecretCiphertext)
	require.Equal(t, "demo-label", all[0].Username)
	_, err = v.Get(ctx, bob, item.ID)
	require.Equal(t, http.StatusNotFound, httpStatus(t, err))
	_, err = v.Get(ctx, Owner{TenantID: 2, UserID: alice.UserID}, item.ID)
	require.Equal(t, http.StatusNotFound, httpStatus(t, err))
	title, label := "work", "updated"
	updated, err := v.Update(ctx, alice, item.ID, LoginPatch{Title: &title, Username: &label, Domains: []string{}})
	require.NoError(t, err)
	require.Equal(t, "work", updated.Title)
	require.Equal(t, types.StringArray{"accounts.example.com"}, updated.Domains)
	got, err := v.Get(ctx, alice, item.ID)
	require.NoError(t, err)
	require.Equal(t, "updated", got.Username)
	require.Equal(t, http.StatusNotFound, httpStatus(t, v.Delete(ctx, bob, item.ID)))
	require.NoError(t, v.Delete(ctx, alice, item.ID))
	_, err = v.Get(ctx, alice, item.ID)
	require.Equal(t, http.StatusNotFound, httpStatus(t, err))
}

func TestVaultRejectsSwappedCiphertext(t *testing.T) {
	v, db := newTestVault(t)
	ctx := context.Background()
	a, err := v.Create(ctx, alice, LoginInput{Site: "a.example", Username: "first"})
	require.NoError(t, err)
	b, err := v.Create(ctx, alice, LoginInput{Site: "b.example", Username: "second"})
	require.NoError(t, err)
	var other types.CredentialVaultItem
	require.NoError(t, db.First(&other, "id = ?", b.ID).Error)
	require.NoError(t, db.Model(&types.CredentialVaultItem{}).Where("id = ?", a.ID).Update("secret_ciphertext", other.SecretCiphertext).Error)
	_, err = v.Get(ctx, alice, a.ID)
	require.Equal(t, http.StatusServiceUnavailable, httpStatus(t, err))
}

func TestVaultValidatesSiteAndLabel(t *testing.T) {
	v, _ := newTestVault(t)
	ctx := context.Background()
	for _, in := range []LoginInput{
		{Site: "https://example.org", Username: "label"},
		{Site: "example.org"},
		{Site: "example.org", Username: strings.Repeat("a", 257)},
	} {
		_, err := v.Create(ctx, alice, in)
		require.Equal(t, http.StatusBadRequest, httpStatus(t, err))
	}
	v.maxItems = 1
	_, err := v.Create(ctx, alice, LoginInput{Site: "example.org", Username: "first"})
	require.NoError(t, err)
	_, err = v.Create(ctx, alice, LoginInput{Site: "example.org", Username: "second"})
	require.Equal(t, http.StatusBadRequest, httpStatus(t, err))
}

func TestVaultWithoutKey(t *testing.T) {
	v, _ := newTestVault(t)
	t.Setenv("SYSTEM_AES_KEY", "")
	assert.False(t, Available())
	_, err := v.Create(context.Background(), alice, LoginInput{Site: "a.com", Username: "label"})
	assert.Equal(t, http.StatusServiceUnavailable, httpStatus(t, err))
}

func TestOwnerFromContext(t *testing.T) {
	ctx := context.WithValue(context.Background(), types.TenantIDContextKey, uint64(7))
	ctx = types.WithPrincipal(ctx, types.Principal{Type: types.PrincipalWebUser, ID: "u1"})
	owner, err := OwnerFromContext(ctx)
	require.NoError(t, err)
	assert.Equal(t, Owner{TenantID: 7, UserID: "web_user:u1"}, owner)

	embed := types.WithPrincipal(context.WithValue(context.Background(), types.TenantIDContextKey, uint64(7)),
		types.Principal{Type: types.PrincipalEmbedVisitor, ID: "7:c:v"})
	_, err = OwnerFromContext(embed)
	assert.Equal(t, http.StatusForbidden, httpStatus(t, err))
}

func TestVaultRequiresDeploymentOptIn(t *testing.T) {
	v, _ := newTestVault(t)
	t.Setenv("OCTO_CREDENTIAL_VAULT", "")
	require.False(t, Available())
	_, err := v.Create(context.Background(), alice, LoginInput{Site: "example.org", Username: "demo-label"})
	require.Equal(t, http.StatusServiceUnavailable, httpStatus(t, err))
	require.Error(t, v.Delete(context.Background(), alice, "synthetic"))
}

func TestVaultRejectsDelegatedAndIMOwners(t *testing.T) {
	base := context.WithValue(context.Background(), types.TenantIDContextKey, uint64(7))
	user := types.Principal{Type: types.PrincipalWebUser, ID: "u1"}
	_, err := OwnerFromContext(types.WithIMKnowledgeScope(types.WithPrincipal(base, user), nil))
	require.Equal(t, http.StatusForbidden, httpStatus(t, err))
	direct := types.WithPrincipal(base, user)
	_, err = OwnerFromContext(types.WithAuditAgentAction(direct, types.AuditAgentAction{AgentID: "assistant"}))
	require.Equal(t, http.StatusForbidden, httpStatus(t, err))
	_, err = OwnerFromContext(types.WithTenantAPIKeyScope(direct, types.TenantAPIKeyScope{FullAccess: true}))
	require.Equal(t, http.StatusForbidden, httpStatus(t, err))
	user.ActingVia = "automation"
	_, err = OwnerFromContext(types.WithPrincipal(base, user))
	require.Equal(t, http.StatusForbidden, httpStatus(t, err))
}

func TestVaultRestrictsDomainsToTheOriginalSite(t *testing.T) {
	v, _ := newTestVault(t)
	ctx := context.Background()
	in := LoginInput{Site: "a.example.com", Username: "demo-label", Domains: []string{"other.example.org"}}
	_, err := v.Create(ctx, alice, in)
	require.Equal(t, http.StatusBadRequest, httpStatus(t, err))
	in.Domains = nil
	item, err := v.Create(ctx, alice, in)
	require.NoError(t, err)
	_, err = v.Update(ctx, alice, item.ID, LoginPatch{Domains: []string{"other.example.org"}})
	require.Equal(t, http.StatusBadRequest, httpStatus(t, err))
}

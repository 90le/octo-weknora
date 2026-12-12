// internal/handler/credential_vault_test.go
package handler

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/WeKnora/internal/application/service/credential"
	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/types"
)

type fakeVault struct {
	created credential.LoginInput
	patched credential.LoginPatch
	deleted string
}

func (f *fakeVault) List(context.Context, credential.Owner, string) ([]*types.CredentialVaultItem, error) {
	return []*types.CredentialVaultItem{{
		ID: "i1", Site: "a.com", Username: "u", SecretCiphertext: "enc:v1:sentinel",
	}}, nil
}

func (f *fakeVault) Create(
	_ context.Context, _ credential.Owner, in credential.LoginInput,
) (*types.CredentialVaultItem, error) {
	f.created = in
	return &types.CredentialVaultItem{ID: "i2", Site: in.Site, SecretCiphertext: "enc:v1:sentinel"}, nil
}

func (f *fakeVault) Update(
	_ context.Context, _ credential.Owner, id string, p credential.LoginPatch,
) (*types.CredentialVaultItem, error) {
	f.patched = p
	return &types.CredentialVaultItem{ID: id}, nil
}

func (f *fakeVault) Delete(_ context.Context, _ credential.Owner, id string) error {
	f.deleted = id
	return nil
}

func vaultRouter(v credentialVault) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(renderAppErrors, asWebUser)
	h := &CredentialVaultHandler{vault: v}
	r.GET("/me/credential-vault", h.List)
	r.POST("/me/credential-vault", h.Create)
	r.PATCH("/me/credential-vault/:id", h.Update)
	r.DELETE("/me/credential-vault/:id", h.Delete)
	return r
}

func TestCredentialVaultHandler(t *testing.T) {
	t.Setenv("OCTO_CREDENTIAL_VAULT", "enabled")
	t.Setenv("SYSTEM_AES_KEY", "kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkk")
	v := &fakeVault{}
	r := vaultRouter(v)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/me/credential-vault?site=a.com", nil))
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"available":true`)
	assert.NotContains(t, w.Body.String(), "sentinel", "ciphertext never leaves the server")

	w = postJSON(r, "/me/credential-vault",
		`{"site":"a.com","domains":["a.com"],"username":"u"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, "u", v.created.Username)
	assert.NotContains(t, w.Body.String(), "sentinel")

	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/me/credential-vault/i1", bytes.NewBufferString(`{"title":"工作"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.NotNil(t, v.patched.Title)
	assert.Nil(t, v.patched.Username)
	assert.Nil(t, v.patched.Domains)

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/me/credential-vault/i1", nil))
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "i1", v.deleted)
}

func renderAppErrors(c *gin.Context) {
	c.Next()
	if len(c.Errors) == 0 {
		return
	}
	if appErr, ok := apperrors.IsAppError(c.Errors.Last().Err); ok {
		c.JSON(appErr.HTTPCode, gin.H{"success": false, "error": gin.H{"message": appErr.Message}})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"success": false})
}

func asWebUser(c *gin.Context) {
	ctx := context.WithValue(c.Request.Context(), types.TenantIDContextKey, uint64(1))
	ctx = types.WithPrincipal(ctx, types.Principal{Type: types.PrincipalWebUser, ID: "u1"})
	c.Request = c.Request.WithContext(ctx)
	c.Set(types.TenantIDContextKey.String(), uint64(1))
	c.Next()
}

func postJSON(r http.Handler, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}

func TestDisabledVaultRejectsWritesBeforeReadingTheBody(t *testing.T) {
	t.Setenv("OCTO_CREDENTIAL_VAULT", "")
	v := &fakeVault{}
	r := vaultRouter(v)
	w := postJSON(r, "/me/credential-vault", "invalid")
	require.Equal(t, http.StatusServiceUnavailable, w.Code)
	require.Zero(t, v.created)
}

func TestCredentialVaultHandlerRejectsTrailingJSON(t *testing.T) {
	t.Setenv("OCTO_CREDENTIAL_VAULT", "enabled")
	t.Setenv("SYSTEM_AES_KEY", "kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkk")
	v := &fakeVault{}
	r := vaultRouter(v)

	w := postJSON(r, "/me/credential-vault",
		`{"site":"a.com","username":"u"} {"site":"other.example"} trailing`)
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Zero(t, v.created, "nothing is saved from a body with trailing content")
	assert.NotContains(t, w.Body.String(), "sentinel")

	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/me/credential-vault/i1",
		bytes.NewBufferString(`{"title":"工作"} {"password":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Nil(t, v.patched.Title)

	w = postJSON(r, "/me/credential-vault", "{\"site\":\"a.com\",\"username\":\"u\"}\n \n")
	assert.Equal(t, http.StatusOK, w.Code, w.Body.String(), "whitespace after the object is still fine")
	assert.Equal(t, "a.com", v.created.Site)
}

func TestAccountLabelsNeverAcceptPasswords(t *testing.T) {
	t.Setenv("OCTO_CREDENTIAL_VAULT", "enabled")
	t.Setenv("SYSTEM_AES_KEY", "kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkk")
	v := &fakeVault{}
	r := vaultRouter(v)
	for _, method := range []string{http.MethodPost, http.MethodPatch} {
		path := "/me/credential-vault"
		if method == http.MethodPatch {
			path += "/i1"
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, path, bytes.NewBufferString("{\"username\":\"u\",\"password\":\"sentinel\"}")))
		require.Equal(t, http.StatusBadRequest, w.Code)
		require.NotContains(t, w.Body.String(), "sentinel")
	}
	require.Zero(t, v.created)
	require.Zero(t, v.patched)
}

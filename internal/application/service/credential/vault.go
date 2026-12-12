// Package credential manages encrypted, owner-scoped account labels for websites.
package credential

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/Tencent/WeKnora/internal/utils"
)

// Owner is whose credentials a call touches. It always comes from the
// authenticated context, never from a request body.
type Owner struct {
	TenantID uint64
	UserID   string
}

// OwnerFromContext returns the signed-in web user acting in person. Embed
// visitors, API keys, IM users and automations own no vault.
func OwnerFromContext(ctx context.Context) (Owner, error) {
	tenantID, ok := types.TenantIDFromContext(ctx)
	if !ok || tenantID == 0 {
		return Owner{}, apperrors.NewUnauthorizedError("workspace context is required")
	}
	p, ok := ctx.Value(types.PrincipalContextKey).(types.Principal)
	_, apiKey := types.TenantAPIKeyScopeFromContext(ctx)
	_, dispatched := types.AuditAgentActionFromContext(ctx)
	if !ok || !p.Valid() || apiKey || dispatched || types.HasIMKnowledgeScope(ctx) ||
		p.Type != types.PrincipalWebUser || p.ActingVia != "" {
		return Owner{}, apperrors.NewForbiddenError("only a signed-in user can use saved credentials")
	}
	return Owner{TenantID: tenantID, UserID: p.StorageID()}, nil
}

// Available reports whether personal account labels can be stored. EncryptAESGCM returns its
// input unchanged without a key, so nothing here may run without one.
func Available() bool {
	return os.Getenv("OCTO_CREDENTIAL_VAULT") == "enabled" && utils.GetAESKey() != nil
}

func errUnavailable() error {
	return apperrors.NewServiceUnavailableError("saved credentials are not enabled on this server")
}

func badRequest(err error) error { return apperrors.NewBadRequestError(err.Error()) }

// LoginInput is a site and a private account label to store.
type LoginInput struct {
	Title    string
	Site     string
	Domains  []string
	Username string
}

// LoginPatch changes some fields of a saved account label. Nil leaves a field as is;
// a non-nil empty Domains resets the list to the site alone.
type LoginPatch struct {
	Title    *string
	Domains  []string
	Username *string
}

// Vault stores account labels for their owner.
type Vault struct {
	repo     interfaces.CredentialVaultRepository
	now      func() time.Time
	maxItems int
}

// NewVault builds a vault over repo.
func NewVault(repo interfaces.CredentialVaultRepository) *Vault {
	return &Vault{repo: repo, now: time.Now, maxItems: types.CredentialVaultMaxItems}
}

// Only account labels are encrypted. No password or other login material
// belongs in this metadata store. An exact kind check prevents a different
// vault record format from being interpreted as an account label.
type sealedLabel struct {
	ItemID   string
	TenantID uint64
	UserID   string
	Site     string
	Label    string
}

// aliasIndex preserves per-owner uniqueness without storing a label in clear.
func aliasIndex(key []byte, row *types.CredentialVaultItem, label string) string {
	mac := hmac.New(sha256.New, key)
	_, _ = fmt.Fprintf(mac, "octo/account-label/v1\x00%d\x00%s\x00%s\x00%s", row.TenantID, row.UserID, row.Site, label)
	return hex.EncodeToString(mac.Sum(nil))
}

func sealLabel(item *types.CredentialVaultItem) (*types.CredentialVaultItem, error) {
	key := utils.GetAESKey()
	if len(key) == 0 || item.Kind != types.CredentialKindLabel {
		return nil, errUnavailable()
	}
	data, err := json.Marshal(sealedLabel{
		ItemID: item.ID, TenantID: item.TenantID, UserID: item.UserID, Site: item.Site, Label: item.Username,
	})
	if err != nil {
		return nil, err
	}
	row := *item
	row.Username = aliasIndex(key, item, item.Username)
	row.SecretCiphertext, err = utils.EncryptAESGCM(string(data), key)
	return &row, err
}

func ownerLabel(item *types.CredentialVaultItem, owner Owner) error {
	key := utils.GetAESKey()
	if len(key) == 0 || item.Kind != types.CredentialKindLabel ||
		item.TenantID != owner.TenantID || item.UserID != owner.UserID ||
		!strings.HasPrefix(item.SecretCiphertext, utils.EncPrefix) {
		return errUnavailable()
	}
	data, err := utils.DecryptAESGCM(item.SecretCiphertext, key)
	var label sealedLabel
	if err != nil || json.Unmarshal([]byte(data), &label) != nil ||
		label.ItemID != item.ID || label.UserID != owner.UserID || label.TenantID != owner.TenantID ||
		label.Site != item.Site || !hmac.Equal([]byte(item.Username), []byte(aliasIndex(key, item, label.Label))) {
		return errUnavailable()
	}
	item.Username = label.Label
	item.SecretCiphertext = ""
	return nil
}

func normalizeTitle(title, site string) (string, error) {
	t := strings.TrimSpace(title)
	if t == "" {
		t = site
	}
	if utf8.RuneCountInString(t) > types.CredentialVaultMaxTitleLen {
		return "", apperrors.NewBadRequestError(
			fmt.Sprintf("title exceeds %d characters", types.CredentialVaultMaxTitleLen))
	}
	return t, nil
}

func normalizeUsername(username string) (string, error) {
	u := strings.TrimSpace(username)
	if u == "" {
		return "", apperrors.NewBadRequestError("account label is required")
	}
	if utf8.RuneCountInString(u) > types.CredentialVaultMaxLabelLen {
		return "", apperrors.NewBadRequestError(
			fmt.Sprintf("username exceeds %d characters", types.CredentialVaultMaxLabelLen))
	}
	return u, nil
}

func mapRepoErr(err error) error {
	switch {
	case errors.Is(err, types.ErrCredentialConflict):
		return apperrors.NewConflictError("a saved credential for this site and username already exists")
	case errors.Is(err, types.ErrCredentialNotFound):
		return apperrors.NewNotFoundError("saved credential not found")
	}
	return err
}

// List returns the owner's saved account labels, optionally for one site.
func (v *Vault) List(ctx context.Context, owner Owner, site string) ([]*types.CredentialVaultItem, error) {
	if !Available() {
		return []*types.CredentialVaultItem{}, nil
	}
	if site != "" {
		s, err := types.NormalizeHost(site)
		if err != nil {
			return nil, badRequest(err)
		}
		site = s
	}
	items, err := v.repo.List(ctx, owner.TenantID, owner.UserID, site)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []*types.CredentialVaultItem{}
	}
	for _, item := range items {
		if err := ownerLabel(item, owner); err != nil {
			return nil, err
		}
	}
	return items, nil
}

// Get returns one saved account label of the owner.
func (v *Vault) Get(ctx context.Context, owner Owner, id string) (*types.CredentialVaultItem, error) {
	if !Available() {
		return nil, errUnavailable()
	}
	item, err := v.repo.Get(ctx, owner.TenantID, owner.UserID, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, apperrors.NewNotFoundError("saved credential not found")
	}
	if err := ownerLabel(item, owner); err != nil {
		return nil, err
	}
	return item, nil
}

// Create stores a new account label.
func (v *Vault) Create(ctx context.Context, owner Owner, in LoginInput) (*types.CredentialVaultItem, error) {
	if !Available() {
		return nil, errUnavailable()
	}
	site, err := types.NormalizeHost(in.Site)
	if err != nil {
		return nil, badRequest(err)
	}
	domains, err := types.NormalizeDomains(site, in.Domains)
	if err != nil {
		return nil, badRequest(err)
	}
	if err := types.CheckSameSite(site, domains); err != nil {
		return nil, badRequest(err)
	}
	title, err := normalizeTitle(in.Title, site)
	if err != nil {
		return nil, err
	}
	username, err := normalizeUsername(in.Username)
	if err != nil {
		return nil, err
	}
	n, err := v.repo.Count(ctx, owner.TenantID, owner.UserID)
	if err != nil {
		return nil, err
	}
	if n >= int64(v.maxItems) {
		return nil, apperrors.NewBadRequestError(fmt.Sprintf("at most %d saved credentials", v.maxItems))
	}
	id := uuid.NewString()
	now := v.now()
	item := &types.CredentialVaultItem{
		ID: id, TenantID: owner.TenantID, UserID: owner.UserID, Kind: types.CredentialKindLabel,
		Title: title, Site: site, Domains: types.StringArray(domains), Username: username,
		CreatedAt: now, UpdatedAt: now,
	}
	row, err := sealLabel(item)
	if err != nil {
		return nil, err
	}
	if err := v.repo.Create(ctx, row); err != nil {
		return nil, mapRepoErr(err)
	}
	return item, nil
}

// Update applies a patch to a saved account label.
func (v *Vault) Update(ctx context.Context, owner Owner, id string, p LoginPatch) (*types.CredentialVaultItem, error) {
	if !Available() {
		return nil, errUnavailable()
	}
	item, err := v.Get(ctx, owner, id)
	if err != nil {
		return nil, err
	}
	if p.Title != nil {
		if item.Title, err = normalizeTitle(*p.Title, item.Site); err != nil {
			return nil, err
		}
	}
	if p.Domains != nil {
		domains, err := types.NormalizeDomains(item.Site, p.Domains)
		if err != nil {
			return nil, badRequest(err)
		}
		if err := types.CheckSameSite(item.Site, domains); err != nil {
			return nil, badRequest(err)
		}
		item.Domains = types.StringArray(domains)
	}
	if p.Username != nil {
		if item.Username, err = normalizeUsername(*p.Username); err != nil {
			return nil, err
		}
	}
	item.UpdatedAt = v.now()
	row, err := sealLabel(item)
	if err != nil {
		return nil, err
	}
	if err := v.repo.Update(ctx, row); err != nil {
		return nil, mapRepoErr(err)
	}
	return item, nil
}

// Delete removes a saved account label.
func (v *Vault) Delete(ctx context.Context, owner Owner, id string) error {
	if !Available() {
		return errUnavailable()
	}
	ok, err := v.repo.Delete(ctx, owner.TenantID, owner.UserID, strings.TrimSpace(id))
	if err != nil {
		return err
	}
	if !ok {
		return apperrors.NewNotFoundError("saved credential not found")
	}
	return nil
}

package octobusiness

import (
	"context"
	"encoding/json"

	"github.com/Tencent/WeKnora/internal/utils"
	"gorm.io/gorm"
)

// octoChannelIDsByAccount lists the tenant's Octo channels whose credentials
// name accountID, enabled ones first. Channel credentials are encrypted at
// rest, so the account is matched after reading each row instead of in SQL.
func octoChannelIDsByAccount(ctx context.Context, db *gorm.DB, tenant uint64, accountID string) []string {
	if accountID == "" {
		return nil
	}
	var rows []struct {
		ID          string
		Credentials string
	}
	err := db.WithContext(ctx).Table("im_channels").Select("id, credentials").
		Where("tenant_id = ? AND platform = 'octo' AND deleted_at IS NULL", tenant).
		Order("enabled DESC, id").Scan(&rows).Error
	if err != nil {
		return nil
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		if octoChannelAccountID(row.Credentials) == accountID {
			ids = append(ids, row.ID)
		}
	}
	return ids
}

// octoChannelAccountID reads account_id out of a stored credentials document,
// whose string values are encrypted when the deployment has an AES key.
func octoChannelAccountID(credentials string) string {
	var creds map[string]any
	if json.Unmarshal([]byte(credentials), &creds) != nil {
		return ""
	}
	accountID, _ := creds["account_id"].(string)
	if accountID == "" {
		return ""
	}
	// A value this deployment cannot decrypt reads as unconfigured, the same
	// way the channel reader treats it, so ciphertext is never matched.
	plain, ok := utils.DecryptStoredSecretLenient(accountID)
	if !ok {
		return ""
	}
	return plain
}

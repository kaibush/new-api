package setting

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
)

const (
	SidebarModulesAdminOptionKey = "SidebarModulesAdmin"
	SidebarLayoutVersion         = 2
	MaxSidebarLayoutBytes        = 32 * 1024
	MaxSidebarGroups             = 20
	MaxSidebarGroupIDRunes       = 32
	MaxSidebarAliasRunes         = 32
	DefaultConsoleLandingPage    = "/dashboard/overview"
)

type SidebarLayoutItem struct {
	ID      string `json:"id"`
	Alias   string `json:"alias,omitempty"`
	Enabled bool   `json:"enabled"`
}

type SidebarLayoutGroup struct {
	ID      string              `json:"id"`
	Alias   string              `json:"alias,omitempty"`
	Enabled bool                `json:"enabled"`
	Items   []SidebarLayoutItem `json:"items"`
}

type SidebarLayoutConfig struct {
	Version     int                  `json:"version"`
	DefaultPage string               `json:"default_page,omitempty"`
	Groups      []SidebarLayoutGroup `json:"groups"`
}

var builtinSidebarGroupIDs = []string{
	"chat",
	"console",
	"personal",
	"admin",
}

var allowedSidebarItemIDs = []string{
	"community",
	"playground",
	"chat_presets",
	"overview",
	"dashboard",
	"channel_status",
	"keys",
	"usage_logs",
	"audit_logs",
	"task_logs",
	"tickets",
	"filter_exemption",
	"wallet",
	"profile",
	"security",
	"checkin_leaderboard",
	"visit_analytics",
	"channels",
	"models",
	"users",
	"user_activity",
	"redemption",
	"subscriptions",
	"system_info",
	"request_processing",
	"plugins",
	"system_settings",
}

var allowedConsoleLandingPages = []string{
	"/dashboard/overview",
	"/dashboard/models",
	"/community",
	"/playground",
	"/channel-status",
	"/keys",
	"/usage-logs/common",
	"/usage-logs/audit",
	"/usage-logs/task",
	"/wallet",
	"/profile",
	"/security",
	"/checkin-leaderboard",
	"/visit-analytics",
	"/channels",
	"/models/metadata",
	"/users",
	"/checkin",
	"/redemption-codes",
	"/subscriptions",
	"/system-info",
	"/task-plugins",
	"/system-settings/site",
}

func isValidSidebarGroupID(id string) bool {
	if id == "" || utf8.RuneCountInString(id) > MaxSidebarGroupIDRunes {
		return false
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func sanitizeSidebarAlias(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	for _, r := range trimmed {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("sidebar alias contains invalid control characters")
		}
	}
	if utf8.RuneCountInString(trimmed) > MaxSidebarAliasRunes {
		return "", fmt.Errorf("sidebar alias exceeds %d characters", MaxSidebarAliasRunes)
	}
	return trimmed, nil
}

// ValidateAndNormalizeSidebarModulesAdmin validates the SidebarModulesAdmin
// option value. V2 layouts are strictly validated and re-serialized canonically;
// legacy V1 payloads remain accepted for backwards compatibility.
func ValidateAndNormalizeSidebarModulesAdmin(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if len(trimmed) > MaxSidebarLayoutBytes {
		return "", fmt.Errorf("sidebar configuration exceeds %d bytes", MaxSidebarLayoutBytes)
	}

	var probe map[string]common.RawMessage
	if err := common.UnmarshalJsonStr(trimmed, &probe); err != nil || probe == nil {
		return "", fmt.Errorf("sidebar configuration must be a JSON object")
	}

	versionRaw, hasVersion := probe["version"]
	if !hasVersion {
		if pageRaw, hasPage := probe["default_page"]; hasPage {
			var page string
			if err := common.Unmarshal(pageRaw, &page); err != nil || (page != "" && !slices.Contains(allowedConsoleLandingPages, page)) {
				return "", fmt.Errorf("invalid default console page")
			}
		}
		return trimmed, nil
	}

	var version int
	if err := common.Unmarshal(versionRaw, &version); err != nil || version != SidebarLayoutVersion {
		return "", fmt.Errorf("unsupported sidebar layout version")
	}

	var layout SidebarLayoutConfig
	if err := common.UnmarshalJsonStr(trimmed, &layout); err != nil {
		return "", fmt.Errorf("invalid sidebar layout configuration: %w", err)
	}

	if layout.DefaultPage == "" {
		layout.DefaultPage = DefaultConsoleLandingPage
	} else if !slices.Contains(allowedConsoleLandingPages, layout.DefaultPage) {
		return "", fmt.Errorf("invalid default console page: %s", layout.DefaultPage)
	}

	if len(layout.Groups) == 0 {
		return "", fmt.Errorf("sidebar layout must contain at least one group")
	}
	if len(layout.Groups) > MaxSidebarGroups {
		return "", fmt.Errorf("sidebar layout exceeds maximum of %d groups", MaxSidebarGroups)
	}

	seenGroups := make(map[string]struct{}, len(layout.Groups))
	seenItems := make(map[string]struct{}, len(allowedSidebarItemIDs))
	normalizedGroups := make([]SidebarLayoutGroup, 0, len(layout.Groups))

	for i := range layout.Groups {
		group := layout.Groups[i]
		if !isValidSidebarGroupID(group.ID) {
			return "", fmt.Errorf("invalid sidebar group id: %q", group.ID)
		}
		if _, dup := seenGroups[group.ID]; dup {
			return "", fmt.Errorf("duplicate sidebar group id: %s", group.ID)
		}
		seenGroups[group.ID] = struct{}{}

		alias, err := sanitizeSidebarAlias(group.Alias)
		if err != nil {
			return "", err
		}
		if !slices.Contains(builtinSidebarGroupIDs, group.ID) && alias == "" {
			return "", fmt.Errorf("custom sidebar group %q requires a name", group.ID)
		}

		normalizedItems := make([]SidebarLayoutItem, 0, len(group.Items))
		for j := range group.Items {
			item := group.Items[j]
			if !slices.Contains(allowedSidebarItemIDs, item.ID) {
				return "", fmt.Errorf("unknown sidebar item id: %s", item.ID)
			}
			if _, dup := seenItems[item.ID]; dup {
				return "", fmt.Errorf("duplicate sidebar item id: %s", item.ID)
			}
			seenItems[item.ID] = struct{}{}

			itemAlias, err := sanitizeSidebarAlias(item.Alias)
			if err != nil {
				return "", err
			}
			if item.ID == "system_settings" && (!item.Enabled || !group.Enabled) {
				return "", fmt.Errorf("system settings entry and its group must remain enabled")
			}
			normalizedItems = append(normalizedItems, SidebarLayoutItem{
				ID:      item.ID,
				Alias:   itemAlias,
				Enabled: item.Enabled,
			})
		}

		normalizedGroups = append(normalizedGroups, SidebarLayoutGroup{
			ID:      group.ID,
			Alias:   alias,
			Enabled: group.Enabled,
			Items:   normalizedItems,
		})
	}

	normalized := SidebarLayoutConfig{
		Version:     SidebarLayoutVersion,
		DefaultPage: layout.DefaultPage,
		Groups:      normalizedGroups,
	}
	encoded, err := common.Marshal(normalized)
	if err != nil {
		return "", fmt.Errorf("failed to serialize sidebar layout: %w", err)
	}
	return string(encoded), nil
}

// IsSidebarFilterExemptionOpen reports whether the filter_exemption sidebar
// entry is enabled under either V2 layout JSON or legacy V1 map JSON.
func IsSidebarFilterExemptionOpen(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}

	var v2 SidebarLayoutConfig
	if err := common.UnmarshalJsonStr(trimmed, &v2); err == nil && v2.Version == SidebarLayoutVersion {
		for i := range v2.Groups {
			group := v2.Groups[i]
			for j := range group.Items {
				if group.Items[j].ID == "filter_exemption" {
					return group.Enabled && group.Items[j].Enabled
				}
			}
		}
		return false
	}

	var legacy struct {
		Personal struct {
			Enabled   *bool `json:"enabled"`
			Exemption bool  `json:"filter_exemption"`
		} `json:"personal"`
	}
	if err := common.UnmarshalJsonStr(trimmed, &legacy); err != nil {
		return false
	}
	return legacy.Personal.Exemption && (legacy.Personal.Enabled == nil || *legacy.Personal.Enabled)
}

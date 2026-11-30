package setting

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateAndNormalizeSidebarModulesAdmin(t *testing.T) {
	t.Run("normalizes valid v2 layout with custom groups and aliases", func(t *testing.T) {
		raw := `{
			"version": 2,
			"default_page": "/playground",
			"groups": [
				{
					"id": "custom_ai",
					"alias": "  AI Studio  ",
					"enabled": true,
					"items": [
						{"id": "playground", "alias": "  Lab  ", "enabled": true},
						{"id": "filter_exemption", "alias": "", "enabled": true}
					]
				},
				{
					"id": "admin",
					"alias": "  ",
					"enabled": true,
					"items": [
						{"id": "system_settings", "alias": "Platform Config", "enabled": true}
					]
				}
			]
		}`
		normalized, err := ValidateAndNormalizeSidebarModulesAdmin(raw)
		require.NoError(t, err)
		assert.Contains(t, normalized, `"alias":"AI Studio"`)
		assert.Contains(t, normalized, `"alias":"Lab"`)
		assert.Contains(t, normalized, `"alias":"Platform Config"`)
		assert.NotContains(t, normalized, `"alias":""`)
		assert.True(t, IsSidebarFilterExemptionOpen(normalized))
	})

	t.Run("accepts empty reset and valid legacy v1 payloads", func(t *testing.T) {
		out, err := ValidateAndNormalizeSidebarModulesAdmin("  ")
		require.NoError(t, err)
		assert.Equal(t, "", out)

		legacy := `{"personal":{"enabled":true,"filter_exemption":true},"default_page":"/dashboard/overview"}`
		out, err = ValidateAndNormalizeSidebarModulesAdmin(legacy)
		require.NoError(t, err)
		assert.Equal(t, legacy, out)
	})

	invalidCases := []struct {
		name string
		raw  string
	}{
		{name: "not json object", raw: `["bad"]`},
		{name: "unsupported version", raw: `{"version":99,"groups":[]}`},
		{name: "empty groups", raw: `{"version":2,"groups":[]}`},
		{name: "invalid default page", raw: `{"version":2,"default_page":"https://evil.test","groups":[{"id":"chat","enabled":true,"items":[]}]}`},
		{name: "legacy invalid default page", raw: `{"default_page":"javascript:alert(1)"}`},
		{name: "unknown item id", raw: `{"version":2,"groups":[{"id":"chat","enabled":true,"items":[{"id":"injected","enabled":true}]}]}`},
		{name: "duplicate item id across groups", raw: `{"version":2,"groups":[{"id":"chat","enabled":true,"items":[{"id":"playground","enabled":true}]},{"id":"console","enabled":true,"items":[{"id":"playground","enabled":true}]}]}`},
		{name: "duplicate group id", raw: `{"version":2,"groups":[{"id":"chat","enabled":true,"items":[]},{"id":"chat","enabled":true,"items":[]}]}`},
		{name: "custom group without alias", raw: `{"version":2,"groups":[{"id":"custom_1","alias":"   ","enabled":true,"items":[]}]}`},
		{name: "invalid group id chars", raw: `{"version":2,"groups":[{"id":"bad group!","alias":"Name","enabled":true,"items":[]}]}`},
		{name: "alias with control char", raw: `{"version":2,"groups":[{"id":"chat","alias":"Line1\nLine2","enabled":true,"items":[]}]}`},
		{name: "alias exceeding 32 runes", raw: `{"version":2,"groups":[{"id":"chat","alias":"` + strings.Repeat("a", 33) + `","enabled":true,"items":[]}]}`},
		{name: "system_settings item disabled", raw: `{"version":2,"groups":[{"id":"admin","enabled":true,"items":[{"id":"system_settings","enabled":false}]}]}`},
		{name: "group holding system_settings disabled", raw: `{"version":2,"groups":[{"id":"custom_ops","alias":"Ops","enabled":false,"items":[{"id":"system_settings","enabled":true}]}]}`},
		{name: "exceeds max bytes", raw: `{"version":2,"pad":"` + strings.Repeat("x", MaxSidebarLayoutBytes) + `"}`},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ValidateAndNormalizeSidebarModulesAdmin(tc.raw)
			require.Error(t, err)
		})
	}
}

func TestIsSidebarFilterExemptionOpen(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want bool
	}{
		{name: "empty defaults closed", raw: "", want: false},
		{name: "invalid json defaults closed", raw: "{bad", want: false},
		{name: "v1 personal enabled and exemption true", raw: `{"personal":{"enabled":true,"filter_exemption":true}}`, want: true},
		{name: "v1 personal enabled omitted and exemption true", raw: `{"personal":{"filter_exemption":true}}`, want: true},
		{name: "v1 personal disabled blocks exemption", raw: `{"personal":{"enabled":false,"filter_exemption":true}}`, want: false},
		{name: "v2 moved to custom enabled group", raw: `{"version":2,"groups":[{"id":"custom_sec","alias":"Safety","enabled":true,"items":[{"id":"filter_exemption","enabled":true}]}]}`, want: true},
		{name: "v2 moved to disabled group", raw: `{"version":2,"groups":[{"id":"custom_sec","alias":"Safety","enabled":false,"items":[{"id":"filter_exemption","enabled":true}]}]}`, want: false},
		{name: "v2 item disabled inside enabled group", raw: `{"version":2,"groups":[{"id":"custom_sec","alias":"Safety","enabled":true,"items":[{"id":"filter_exemption","enabled":false}]}]}`, want: false},
		{name: "v2 item missing defaults closed", raw: `{"version":2,"groups":[{"id":"personal","enabled":true,"items":[{"id":"wallet","enabled":true}]}]}`, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, IsSidebarFilterExemptionOpen(tc.raw))
		})
	}
}

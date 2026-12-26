package operation_setting

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
)

func TestQuotaDisplay(t *testing.T) {
	cfg := GetGeneralSetting()
	old, rate := *cfg, USDExchangeRate
	t.Cleanup(func() { *cfg = old; USDExchangeRate = rate })
	USDExchangeRate = 7
	for _, tc := range []struct {
		kind, symbol string
		rate         float64
		value, unit  string
	}{
		{QuotaDisplayTypeUSD, "", 1, "＄1.000000", " 额度"},
		{QuotaDisplayTypeCNY, "", 1, "¥7.000000", " 额度"},
		{QuotaDisplayTypeCustom, "€", 1.5, "€1.500000", " 额度"},
		{QuotaDisplayTypeCustom, "", 0, "¤1.000000", " 额度"},
		{QuotaDisplayTypeTokens, "", 1, "500000", " 点额度"},
	} {
		cfg.QuotaDisplayType = tc.kind
		cfg.CustomCurrencySymbol = tc.symbol
		cfg.CustomCurrencyExchangeRate = tc.rate
		if got := FormatQuota(int(common.QuotaPerUnit)); got != tc.value {
			t.Errorf("%s: %s", tc.kind, got)
		}
		if got := FormatQuotaWithUnit(int(common.QuotaPerUnit)); got != tc.value+tc.unit {
			t.Errorf("%s: %s", tc.kind, got)
		}
	}
}

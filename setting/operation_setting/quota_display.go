package operation_setting

import (
	"fmt"

	"github.com/QuantumNous/new-api/common"
)

func FormatQuota(quota int) string {
	if GetQuotaDisplayType() == QuotaDisplayTypeTokens {
		return fmt.Sprint(quota)
	}
	symbol := GetCurrencySymbol()
	if GetQuotaDisplayType() != QuotaDisplayTypeCNY && GetQuotaDisplayType() != QuotaDisplayTypeCustom {
		symbol = "＄"
	}
	return fmt.Sprintf("%s%.6f", symbol, float64(quota)/common.QuotaPerUnit*GetUsdToCurrencyRate(USDExchangeRate))
}

func FormatQuotaWithUnit(quota int) string {
	if GetQuotaDisplayType() == QuotaDisplayTypeTokens {
		return FormatQuota(quota) + " 点额度"
	}
	return FormatQuota(quota) + " 额度"
}

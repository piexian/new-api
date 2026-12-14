package ratio_setting

import (
	"math"
	"testing"
)

func TestMiniMaxAndDeepSeekFlashDefaultPricing(t *testing.T) {
	InitRatioSettings()

	rmbCases := []struct {
		model        string
		wantInRMB    float64
		wantOutRMB   float64
		wantCacheRMB float64
	}{
		{"MiniMax-M4", 5.00, 20.00, 0.30},
		{"MiniMax-M4-Highspeed", 10.00, 40.00, 0.60},
		{"MiniMax-Internal-Model", 5.00, 20.00, 0.30},
		{"MiniMax-M3.1-Flash", 1.00, 4.00, 0.10},
	}
	for _, c := range rmbCases {
		ratio, ok, _ := GetModelRatio(c.model)
		if !ok {
			t.Errorf("%s: missing builtin ratio", c.model)
			continue
		}
		inRMB := ratio * 2 * USD2RMB
		if math.Abs(inRMB-c.wantInRMB) > 1e-9 {
			t.Errorf("%s: input = ¥%v/M, want ¥%v/M", c.model, inRMB, c.wantInRMB)
		}
		outRMB := inRMB * GetCompletionRatio(c.model)
		if math.Abs(outRMB-c.wantOutRMB) > 1e-9 {
			t.Errorf("%s: output = ¥%v/M, want ¥%v/M", c.model, outRMB, c.wantOutRMB)
		}
		cacheRatio, cacheOK := GetCacheRatio(c.model)
		if !cacheOK {
			t.Errorf("%s: missing builtin cache ratio", c.model)
			continue
		}
		cacheRMB := inRMB * cacheRatio
		if math.Abs(cacheRMB-c.wantCacheRMB) > 1e-9 {
			t.Errorf("%s: cache read = ¥%v/M, want ¥%v/M", c.model, cacheRMB, c.wantCacheRMB)
		}
		createRatio, createOK := GetCreateCacheRatio(c.model)
		if !createOK || createRatio != 1 {
			t.Errorf("%s: create cache ratio = %v (ok=%v), want 1", c.model, createRatio, createOK)
		}
	}

	// MiniMax 托管的大写 DeepSeek-Flash 与 deepseek-flash 保持同价。
	dsRatio, ok, _ := GetModelRatio("DeepSeek-Flash")
	if !ok || math.Abs(dsRatio-0.15) > 1e-9 {
		t.Fatalf("DeepSeek-Flash model ratio = %v (ok=%v), want 0.15", dsRatio, ok)
	}
	if got := GetCompletionRatio("DeepSeek-Flash"); got != 4 {
		t.Fatalf("DeepSeek-Flash completion ratio = %v, want 4", got)
	}
	if got, ok := GetCacheRatio("DeepSeek-Flash"); !ok || math.Abs(got-0.02) > 1e-9 {
		t.Fatalf("DeepSeek-Flash cache ratio = %v (ok=%v), want 0.02", got, ok)
	}
	if got, ok := GetCreateCacheRatio("DeepSeek-Flash"); !ok || got != 1 {
		t.Fatalf("DeepSeek-Flash create cache ratio = %v (ok=%v), want 1", got, ok)
	}
}

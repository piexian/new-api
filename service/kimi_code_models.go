package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
)

const kimiCodeModelsTimeout = 15 * time.Second

// FetchKimiCodeModels 拉取 {root}/v1/models，保持上游顺序并去重非空 id。
func FetchKimiCodeModels(ctx context.Context, proxyURL, baseURL, accessToken string) ([]string, error) {
	accessToken = strings.TrimSpace(accessToken)
	if accessToken == "" {
		return nil, errors.New("kimi code access_token is empty")
	}
	apiBase, ok := KimiCodeAPIBase(baseURL)
	if !ok {
		return nil, errors.New("invalid kimi code base_url")
	}
	client, err := GetHttpClientWithProxy(strings.TrimSpace(proxyURL))
	if err != nil {
		return nil, err
	}
	if client == nil {
		client = &http.Client{Timeout: kimiCodeModelsTimeout}
	} else {
		clientCopy := *client
		clientCopy.Timeout = kimiCodeModelsTimeout
		client = &clientCopy
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(apiBase, "/")+"/models", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	for name, value := range KimiCodeDeviceHeaders("") {
		if name == "X-Msh-Client-Metadata" {
			continue
		}
		req.Header.Set(name, value)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusPaymentRequired || resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("kimi code models authentication failed (http %d)", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errEnvelope map[string]any
		_ = common.Unmarshal(raw, &errEnvelope)
		detail := extractKimiCodeErrorMessage(errEnvelope)
		if detail != "" {
			return nil, fmt.Errorf("kimi code models request failed (http %d): %s", resp.StatusCode, detail)
		}
		return nil, fmt.Errorf("kimi code models request failed (http %d)", resp.StatusCode)
	}

	var payload struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := common.Unmarshal(raw, &payload); err != nil || payload.Data == nil {
		return nil, errors.New("kimi code models response is invalid")
	}
	seen := make(map[string]struct{}, len(payload.Data))
	models := make([]string, 0, len(payload.Data))
	for _, item := range payload.Data {
		id := strings.TrimSpace(item.ID)
		if id == "" {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		models = append(models, id)
	}
	return models, nil
}

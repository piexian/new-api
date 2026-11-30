package cloudflare

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/service"
)

// CatalogModel 是 GET /client/v4/accounts/{account_id}/ai/models/search 返回的模型条目。
type CatalogModel struct {
	Name       string            `json:"name"`
	Task       CatalogTask       `json:"task"`
	Properties []CatalogProperty `json:"properties"`
}

type CatalogTask struct {
	Name string `json:"name"`
}

type CatalogProperty struct {
	PropertyID string          `json:"property_id"`
	Value      json.RawMessage `json:"value"`
}

type catalogResponse struct {
	Success bool           `json:"success"`
	Result  []CatalogModel `json:"result"`
	Errors  []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

const modelSearchPageSize = 200

// FetchCatalog 拉取账号可见的 Workers AI 模型目录。
// include_deprecated=true 让调用方按 planned_deprecation_date 自行区分活跃与待下线模型，
// 避免把仍可调用的废弃模型误判成"上游已删除"。
func FetchCatalog(ctx context.Context, baseURL string, accountID string, apiKey string, proxyURL string) ([]CatalogModel, error) {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return nil, fmt.Errorf("cloudflare account id is required")
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = constant.ChannelBaseURLs[constant.ChannelCloudflare]
	}
	requestURL := fmt.Sprintf("%s/client/v4/accounts/%s/ai/models/search?per_page=%d&include_deprecated=true",
		baseURL, accountID, modelSearchPageSize)

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))

	client, err := service.GetHttpClientWithProxy(proxyURL)
	if err != nil {
		return nil, err
	}
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("models search failed with status %d", response.StatusCode)
	}

	var parsed catalogResponse
	if err := common.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	if !parsed.Success {
		message := "models search failed"
		if len(parsed.Errors) > 0 && parsed.Errors[0].Message != "" {
			message = parsed.Errors[0].Message
		}
		return nil, fmt.Errorf("%s", message)
	}
	return parsed.Result, nil
}

// PlannedDeprecationDate 返回上游声明的下线日期，空字符串表示模型仍在售。
func PlannedDeprecationDate(model CatalogModel) string {
	for _, property := range model.Properties {
		if property.PropertyID != "planned_deprecation_date" {
			continue
		}
		var date string
		if err := common.Unmarshal(property.Value, &date); err != nil {
			return ""
		}
		return strings.TrimSpace(date)
	}
	return ""
}

// AllModelNames 返回目录里的全部模型名，用于识别"上游已彻底删除"的模型。
func AllModelNames(models []CatalogModel) []string {
	names := make([]string, 0, len(models))
	for _, model := range models {
		if name := strings.TrimSpace(model.Name); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// ActiveModelNames 只返回未声明下线日期的模型，用于自动添加新模型。

// SyncModelNames 返回自动同步用的对比清单: 在售模型, 外加仍配置在渠道里的待下线模型。
// 待下线模型既不会被当作新增候选, 也不会因为不在在售清单里被误报成"上游已删除"。
func SyncModelNames(models []CatalogModel, localModels []string) []string {
	catalogSet := make(map[string]struct{}, len(models))
	for _, name := range AllModelNames(models) {
		catalogSet[name] = struct{}{}
	}
	active := ActiveModelNames(models)
	selected := make(map[string]struct{}, len(active))
	names := make([]string, 0, len(active)+len(localModels))
	for _, name := range active {
		if _, ok := selected[name]; ok {
			continue
		}
		selected[name] = struct{}{}
		names = append(names, name)
	}
	for _, name := range localModels {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if _, ok := catalogSet[name]; !ok {
			continue
		}
		if _, ok := selected[name]; ok {
			continue
		}
		selected[name] = struct{}{}
		names = append(names, name)
	}
	return names
}
func ActiveModelNames(models []CatalogModel) []string {
	names := make([]string, 0, len(models))
	for _, model := range models {
		if PlannedDeprecationDate(model) != "" {
			continue
		}
		if name := strings.TrimSpace(model.Name); name != "" {
			names = append(names, name)
		}
	}
	return names
}

var catalogTaskIndex = buildCatalogTaskIndex()

func buildCatalogTaskIndex() map[string]string {
	index := make(map[string]string, len(ModelList))
	for _, group := range catalogGroups {
		for _, name := range group.Models {
			index[strings.ToLower(name)] = group.Task
		}
	}
	return index
}

// EndpointTypeForModel 按上游 task 为渠道测试选择端点; 快照之外的模型按名称特征回落。
func EndpointTypeForModel(model string) constant.EndpointType {
	name := strings.ToLower(strings.TrimSpace(model))
	switch catalogTaskIndex[name] {
	case TaskTextEmbeddings, TaskMultimodalEmbeddings:
		return constant.EndpointTypeEmbeddings
	case TaskTextToImage:
		return constant.EndpointTypeImageGeneration
	case TaskTextToSpeech:
		return constant.EndpointTypeAudioSpeech
	case TaskSpeechRecognition:
		return constant.EndpointTypeAudioTranscription
	case TaskTextClassification:
		if strings.Contains(name, "reranker") {
			return constant.EndpointTypeJinaRerank
		}
	case TaskTextGeneration:
		if IsSystemOneModel(name) {
			return constant.EndpointTypeTypeSafe
		}
		return constant.EndpointTypeOpenAI
	}

	switch {
	case strings.Contains(name, "reranker"):
		return constant.EndpointTypeJinaRerank
	case strings.Contains(name, "embedding"), strings.Contains(name, "bge-"):
		return constant.EndpointTypeEmbeddings
	case strings.Contains(name, "aura-"):
		return constant.EndpointTypeAudioSpeech
	case strings.Contains(name, "whisper"):
		return constant.EndpointTypeAudioTranscription
	case strings.Contains(name, "flux"), strings.Contains(name, "lucid-origin"), strings.Contains(name, "phoenix"):
		return constant.EndpointTypeImageGeneration
	case IsSystemOneModel(name):
		return constant.EndpointTypeTypeSafe
	}
	return constant.EndpointTypeOpenAI
}

// IsSystemOneModel 判断模型是否走 /v1/systemone 的结构化评估端点。
func IsSystemOneModel(model string) bool {
	name := strings.ToLower(strings.TrimSpace(model))
	return strings.Contains(name, "clef") || strings.Contains(name, "clairic")
}

// IsClairicModel 判断模型是否属于 clairic 抽取模型家族 (请求体用 fields 而非 questions)。
func IsClairicModel(model string) bool {
	return strings.Contains(strings.ToLower(strings.TrimSpace(model)), "clairic")
}

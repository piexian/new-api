package jina

var ModelList = []string{
	// 模型目录来自 https://api.jina.ai/v1/models（去掉 jina-ai/ 前缀）；
	// 本渠道仅转发 embedding / rerank，目录中的 OCR、VLM、reader-lm 不收录。
	// embedding
	"jina-embeddings-v5-text-small",
	"jina-embeddings-v5-text-nano",
	"jina-embeddings-v5-omni-small",
	"jina-embeddings-v5-omni-nano",
	"jina-embeddings-v4",
	"jina-embeddings-v3",
	"jina-embeddings-v2-base-en",
	"jina-embeddings-v2-base-zh",
	"jina-embeddings-v2-base-de",
	"jina-embeddings-v2-base-es",
	"jina-embeddings-v2-base-code",
	"jina-embedding-b-en-v1",
	"jina-code-embeddings-0.5b",
	"jina-code-embeddings-1.5b",
	"jina-clip-v1",
	"jina-clip-v2",
	// rerank
	"jina-reranker-v3.5",
	"jina-reranker-v3",
	"jina-reranker-v2-base-multilingual",
	"jina-reranker-v1-base-en",
	"jina-reranker-v1-turbo-en",
	"jina-reranker-v1-tiny-en",
	"jina-reranker-m0",
	"jina-colbert-v1-en",
	"jina-colbert-v2",
}

var ChannelName = "jina"

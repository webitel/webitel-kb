package embedding

import (
	"context"
	"errors"
	"fmt"

	"github.com/webitel/webitel-go-kit/infra/transport/httpclient"
)

// azureRoute is the OpenAI embeddings route under the root of an Azure OpenAI
// resource.
const azureRoute = "openai/v1/embeddings"

const azureKeyHeader = "api-key"

// Azure calls an Azure OpenAI resource over its v1 API. Only embedding is
// implemented.
type Azure struct {
	client *httpclient.Client
}

// NewAzure builds an Azure provider.
func NewAzure(client *httpclient.Client) *Azure {
	return &Azure{client: client}
}

// Embed calls the resource at the registered endpoint; the model reference is
// the deployment name.
func (a *Azure) Embed(ctx context.Context, req EmbedRequest) (EmbedResult, error) {
	if req.Endpoint == "" {
		return EmbedResult{}, errors.New("embedding: azure resource url is required")
	}

	headers := map[string]string{azureKeyHeader: req.APIKey}

	return embed(ctx, a.client, req.Endpoint, azureRoute, headers, req, req.Dimensions)
}

func (a *Azure) Rerank(context.Context, RerankRequest) (RerankResult, error) {
	return RerankResult{}, fmt.Errorf("%w: azure rerank", ErrUnsupported)
}

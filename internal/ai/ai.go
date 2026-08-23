// Package ai is the copilot seam: a narrow completion interface so the rest
// of the app never imports an SDK, and tests substitute a fake. The one real
// implementation calls Claude through AWS Bedrock.
package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
)

// Client produces one completion. Implementations must be safe for
// concurrent use.
type Client interface {
	Complete(ctx context.Context, system, user string, maxTokens int) (string, error)
}

// Bedrock calls Claude via the Bedrock runtime using the standard AWS
// credential chain (env vars in this deployment; rule 1).
type Bedrock struct {
	rt      *bedrockruntime.Client
	modelID string
}

func NewBedrock(ctx context.Context, modelID string) (*Bedrock, error) {
	cfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("aws config: %w", err)
	}
	return &Bedrock{rt: bedrockruntime.NewFromConfig(cfg), modelID: modelID}, nil
}

type anthropicRequest struct {
	AnthropicVersion string             `json:"anthropic_version"`
	MaxTokens        int                `json:"max_tokens"`
	System           string             `json:"system,omitempty"`
	Messages         []anthropicMessage `json:"messages"`
}

type anthropicMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type anthropicResponse struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}

func (b *Bedrock) Complete(ctx context.Context, system, user string, maxTokens int) (string, error) {
	body, err := json.Marshal(anthropicRequest{
		AnthropicVersion: "bedrock-2023-05-31",
		MaxTokens:        maxTokens,
		System:           system,
		Messages:         []anthropicMessage{{Role: "user", Content: user}},
	})
	if err != nil {
		return "", err
	}
	out, err := b.rt.InvokeModel(ctx, &bedrockruntime.InvokeModelInput{
		ModelId:     aws.String(b.modelID),
		ContentType: aws.String("application/json"),
		Body:        body,
	})
	if err != nil {
		return "", fmt.Errorf("bedrock invoke: %w", err)
	}
	var resp anthropicResponse
	if err := json.Unmarshal(out.Body, &resp); err != nil {
		return "", fmt.Errorf("bedrock response: %w", err)
	}
	// Reasoning-capable models emit thinking blocks before the text block;
	// only the text blocks are the answer.
	var text strings.Builder
	for _, c := range resp.Content {
		if c.Type == "text" {
			text.WriteString(c.Text)
		}
	}
	if text.Len() == 0 {
		return "", fmt.Errorf("bedrock returned no text content")
	}
	return text.String(), nil
}

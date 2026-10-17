// Package ai is the copilot seam: a narrow completion interface so the rest
// of the app never imports an SDK, and tests substitute a fake. The one real
// implementation calls Claude through AWS Bedrock.
package ai

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
)

// ErrMaxTokens means the model used its whole output budget before finishing.
// Current models think before they answer and the thinking counts against
// max_tokens, so this can arrive with no text at all or with JSON cut off
// midway. Callers can split the work and try again; resending the same
// request rarely helps.
var ErrMaxTokens = errors.New("the model ran out of output room before finishing")

// ErrRefused means the model's safety classifiers declined the request.
var ErrRefused = errors.New("the model declined this request")

// Client produces one completion. Implementations must be safe for
// concurrent use.
type Client interface {
	Complete(ctx context.Context, system, user string, maxTokens int) (string, error)
	// CompleteDoc sends a document (today: a PDF) alongside the prompt, so the
	// model reads layout and scans natively instead of a lossy text dump.
	CompleteDoc(ctx context.Context, system, user string, doc []byte, mediaType string, maxTokens int) (string, error)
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
	Content any    `json:"content"` // string, or []contentBlock with a document
}

type contentBlock struct {
	Type   string       `json:"type"`
	Text   string       `json:"text,omitempty"`
	Source *blockSource `json:"source,omitempty"`
}

type blockSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

type anthropicResponse struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	StopReason string `json:"stop_reason"`
}

func (b *Bedrock) Complete(ctx context.Context, system, user string, maxTokens int) (string, error) {
	return b.invoke(ctx, anthropicRequest{
		AnthropicVersion: "bedrock-2023-05-31",
		MaxTokens:        maxTokens,
		System:           system,
		Messages:         []anthropicMessage{{Role: "user", Content: user}},
	})
}

func (b *Bedrock) CompleteDoc(ctx context.Context, system, user string, doc []byte, mediaType string, maxTokens int) (string, error) {
	return b.invoke(ctx, anthropicRequest{
		AnthropicVersion: "bedrock-2023-05-31",
		MaxTokens:        maxTokens,
		System:           system,
		Messages: []anthropicMessage{{Role: "user", Content: []contentBlock{
			{Type: "document", Source: &blockSource{
				Type: "base64", MediaType: mediaType,
				Data: base64.StdEncoding.EncodeToString(doc),
			}},
			{Type: "text", Text: user},
		}}},
	})
}

func (b *Bedrock) invoke(ctx context.Context, reqBody anthropicRequest) (string, error) {
	body, err := json.Marshal(reqBody)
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
	// Check why the model stopped before reading its text: a truncated answer
	// would otherwise surface as a confusing parse error in the caller.
	switch resp.StopReason {
	case "max_tokens":
		return "", ErrMaxTokens
	case "refusal":
		return "", ErrRefused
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

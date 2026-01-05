package claude

import (
	"context"
	"fmt"
	"strings"

	"github.com/liushuangls/go-anthropic/v2"
)

type Client struct {
	client    *anthropic.Client
	model     string
	maxTokens int
}

func New(apiKey, model string, maxTokens int) *Client {
	return &Client{
		client:    anthropic.NewClient(apiKey),
		model:     model,
		maxTokens: maxTokens,
	}
}

func (c *Client) GenerateDiffSummary(ctx context.Context, oldContent, newContent string) (string, error) {
	prompt := fmt.Sprintf(`Compare these two versions of a Java JEP (JDK Enhancement Proposal) and provide a brief, human-readable summary of what changed. Focus on the most significant changes.

Previous version:
%s

New version:
%s

Summarize the changes in 2-3 sentences. Be concise and focus on technical changes.`, truncateContent(oldContent, 15000), truncateContent(newContent, 15000))

	resp, err := c.client.CreateMessages(ctx, anthropic.MessagesRequest{
		Model:     anthropic.Model(c.model),
		MaxTokens: c.maxTokens,
		Messages: []anthropic.Message{
			{
				Role:    anthropic.RoleUser,
				Content: []anthropic.MessageContent{{Type: "text", Text: &prompt}},
			},
		},
	})
	if err != nil {
		return "", fmt.Errorf("claude api: %w", err)
	}

	if len(resp.Content) == 0 {
		return "", fmt.Errorf("claude api: empty response")
	}

	var result strings.Builder
	for _, content := range resp.Content {
		if content.Type == "text" && content.Text != nil {
			result.WriteString(*content.Text)
		}
	}

	return result.String(), nil
}

func (c *Client) GenerateNewJEPSummary(ctx context.Context, title, content string) (string, error) {
	prompt := fmt.Sprintf(`This is a new Java JEP (JDK Enhancement Proposal). Provide a brief 1-2 sentence summary of what this JEP proposes.

Title: %s

Content:
%s

Summarize what this JEP proposes in 1-2 sentences. Be concise and focus on the main purpose.`, title, truncateContent(content, 15000))

	resp, err := c.client.CreateMessages(ctx, anthropic.MessagesRequest{
		Model:     anthropic.Model(c.model),
		MaxTokens: c.maxTokens,
		Messages: []anthropic.Message{
			{
				Role:    anthropic.RoleUser,
				Content: []anthropic.MessageContent{{Type: "text", Text: &prompt}},
			},
		},
	})
	if err != nil {
		return "", fmt.Errorf("claude api: %w", err)
	}

	if len(resp.Content) == 0 {
		return "", fmt.Errorf("claude api: empty response")
	}

	var result strings.Builder
	for _, content := range resp.Content {
		if content.Type == "text" && content.Text != nil {
			result.WriteString(*content.Text)
		}
	}

	return result.String(), nil
}

func truncateContent(content string, maxLen int) string {
	if len(content) <= maxLen {
		return content
	}
	return content[:maxLen] + "\n...[truncated]"
}

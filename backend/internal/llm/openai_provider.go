package llm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/openai/openai-go"
	"github.com/openai/openai-go/option"
	"github.com/openai/openai-go/packages/ssestream"
)

// OpenAIProvider implements the Provider interface for OpenAI
type OpenAIProvider struct{}

// NewOpenAIProvider creates a new OpenAI provider
func NewOpenAIProvider() *OpenAIProvider {
	return &OpenAIProvider{}
}

// Name returns the provider name
func (p *OpenAIProvider) Name() string {
	return "openai"
}

// CreateClient creates a new OpenAI client with the given configuration
func (p *OpenAIProvider) CreateClient(config ProviderConfig) (Client, error) {
	var httpClient *http.Client
	if config.HTTPClient != nil {
		if hc, ok := config.HTTPClient.(*http.Client); ok {
			httpClient = hc
		}
	}

	if httpClient == nil {
		timeout := config.Timeout
		if timeout == 0 {
			timeout = 5 * time.Minute
		}
		httpClient = &http.Client{
			Timeout: timeout,
		}
	}

	originalTransport := httpClient.Transport
	if originalTransport == nil {
		originalTransport = http.DefaultTransport
	}

	if httpTransport, ok := originalTransport.(*http.Transport); ok {
		cloned := httpTransport.Clone()
		cloned.ResponseHeaderTimeout = 5 * time.Minute
		cloned.ExpectContinueTimeout = 1 * time.Second
		cloned.IdleConnTimeout = 90 * time.Second
		originalTransport = cloned
	}

	httpClient.Transport = originalTransport

	opts := []option.RequestOption{
		option.WithAPIKey(config.APIKey),
		option.WithBaseURL(config.BaseURL),
		option.WithHTTPClient(httpClient),
	}

	client := openai.NewClient(opts...)

	return &OpenAIClient{client: client, config: config}, nil
}

// OpenAIClient implements the Client interface for OpenAI
type OpenAIClient struct {
	client openai.Client
	config ProviderConfig
}

// Close closes the OpenAI client
func (c *OpenAIClient) Close() error {
	return nil
}

// CreateChatCompletion creates a non-streaming chat completion
func (c *OpenAIClient) CreateChatCompletion(ctx context.Context, req *ChatCompletionRequest) (*ChatCompletionResponse, error) {
	if req.JSONMode && len(req.Messages) > 0 && req.Messages[0].Role == RoleSystem {
		req.Messages[0].Content += " You must respond with valid JSON only. No markdown, no explanations, just clean JSON."
	}

	oaiReq := openai.ChatCompletionNewParams{
		Model:          req.Model,
		Messages:       convertMessagesToOpenAI(req.Messages),
		Temperature:    openai.Float(req.Temperature),
		MaxTokens:      openai.Int(int64(req.MaxTokens)),
		ResponseFormat: openAIResponseFormat(req, responseFormatSupport{JSONObject: true, JSONSchema: true}),
	}

	if req.PresencePenalty != 0 {
		oaiReq.PresencePenalty = openai.Float(req.PresencePenalty)
	}

	var reqOpts []option.RequestOption
	if req.ThinkingLevel != "" {
		reqOpts = append(reqOpts, option.WithJSONSet("reasoning_effort", req.ThinkingLevel))
	}
	resp, err := c.client.Chat.Completions.New(ctx, oaiReq, reqOpts...)
	if err != nil && IsResponseFormatUnsupportedError(err) {
		log.Printf("OpenAI rejected response_format (%v); retrying without it", err)
		oaiReq.ResponseFormat = openai.ChatCompletionNewParamsResponseFormatUnion{}
		resp, err = c.client.Chat.Completions.New(ctx, oaiReq, reqOpts...)
	}
	if err != nil {
		return nil, err
	}

	if resp == nil {
		return nil, fmt.Errorf("received nil response from OpenAI API")
	}

	result := &ChatCompletionResponse{}
	for _, choice := range resp.Choices {
		result.Choices = append(result.Choices, struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		}{
			Message: struct {
				Content string `json:"content"`
			}{
				Content: choice.Message.Content,
			},
		})
	}

	return result, nil
}

// CreateChatCompletionStream creates a streaming chat completion
func (c *OpenAIClient) CreateChatCompletionStream(ctx context.Context, req *ChatCompletionRequest) (ChatCompletionStream, error) {
	if req.JSONMode && len(req.Messages) > 0 && req.Messages[0].Role == RoleSystem {
		req.Messages[0].Content += " You must respond with valid JSON only. No markdown, no explanations, just clean JSON."
	}

	oaiReq := openai.ChatCompletionNewParams{
		Model:          req.Model,
		Messages:       convertMessagesToOpenAI(req.Messages),
		Temperature:    openai.Float(req.Temperature),
		MaxTokens:      openai.Int(int64(req.MaxTokens)),
		ResponseFormat: openAIResponseFormat(req, responseFormatSupport{JSONObject: true, JSONSchema: true}),
	}

	if req.PresencePenalty != 0 {
		oaiReq.PresencePenalty = openai.Float(req.PresencePenalty)
	}

	var reqOpts []option.RequestOption
	if req.ThinkingLevel != "" {
		reqOpts = append(reqOpts, option.WithJSONSet("reasoning_effort", req.ThinkingLevel))
	}
	stream := c.client.Chat.Completions.NewStreaming(ctx, oaiReq, reqOpts...)
	if stream == nil {
		return nil, errors.New("failed to create streaming chat completion: stream is nil")
	}

	return &OpenAIStream{stream: stream}, nil
}

// EstimateTokensFromMessages estimates the number of tokens in the messages
func (c *OpenAIClient) EstimateTokensFromMessages(messages []Message) *TokenEstimate {
	totalChars := 0
	for _, msg := range messages {
		totalChars += len(msg.Content)
	}

	estimatedTokens := totalChars / 4
	if estimatedTokens < 1 {
		estimatedTokens = 1
	}

	return &TokenEstimate{
		EstimatedTokens: estimatedTokens,
	}
}

// OpenAIStream implements the ChatCompletionStream interface for OpenAI
type OpenAIStream struct {
	stream *ssestream.Stream[openai.ChatCompletionChunk]
}

// Recv receives the next response from the stream
func (s *OpenAIStream) Recv() (*ChatCompletionStreamResponse, error) {
	if s.stream == nil {
		return nil, errors.New("stream is nil")
	}

	if !s.stream.Next() {
		err := s.stream.Err()
		if err == nil {
			return nil, io.EOF
		}
		return nil, err
	}

	resp := s.stream.Current()
	result := &ChatCompletionStreamResponse{}

	if len(resp.Choices) == 0 {
		return nil, io.EOF
	}

	for _, choice := range resp.Choices {
		if choice.Delta.Content != "" {
			result.Choices = append(result.Choices, struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			}{
				Delta: struct {
					Content string `json:"content"`
				}{
					Content: choice.Delta.Content,
				},
			})
		}
		if choice.FinishReason != "" {
			return result, io.EOF
		}
	}

	return result, nil
}

// Close closes the stream
func (s *OpenAIStream) Close() error {
	if s.stream == nil {
		return nil
	}
	return s.stream.Close()
}

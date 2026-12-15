package llm

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/openai/openai-go"
)

const testSchema = `{"type":"object","properties":{"a":{"type":"string"}},"required":["a"],"additionalProperties":false}`

func TestOpenAIResponseFormatPrefersSchema(t *testing.T) {
	req := &ChatCompletionRequest{JSONMode: true, JSONSchema: json.RawMessage(testSchema)}
	rf := openAIResponseFormat(req, responseFormatSupport{JSONObject: true, JSONSchema: true})
	if rf.OfJSONSchema == nil {
		t.Fatal("expected json_schema response format")
	}
	if rf.OfJSONSchema.JSONSchema.Name != "response" {
		t.Fatalf("got name %q", rf.OfJSONSchema.JSONSchema.Name)
	}
	if !rf.OfJSONSchema.JSONSchema.Strict.Value {
		t.Fatal("expected strict schema")
	}
	if _, ok := rf.OfJSONSchema.JSONSchema.Schema.(map[string]any); !ok {
		t.Fatalf("unexpected schema payload %#v", rf.OfJSONSchema.JSONSchema.Schema)
	}
	if rf.OfJSONObject != nil {
		t.Fatal("did not expect json_object alongside json_schema")
	}
}

func TestOpenAIResponseFormatJSONObject(t *testing.T) {
	rf := openAIResponseFormat(&ChatCompletionRequest{JSONMode: true}, responseFormatSupport{JSONObject: true})
	if rf.OfJSONObject == nil {
		t.Fatal("expected json_object response format")
	}
	if got := string(rf.OfJSONObject.Type); got != "json_object" {
		t.Fatalf("got type %q", got)
	}
	data, err := json.Marshal(openai.ChatCompletionNewParams{Model: "test-model", ResponseFormat: rf})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"type":"json_object"`) {
		t.Fatalf("expected json_object in %s", data)
	}
}

func TestOpenAIResponseFormatNoJSONMode(t *testing.T) {
	rf := openAIResponseFormat(&ChatCompletionRequest{}, responseFormatSupport{JSONObject: true, JSONSchema: true})
	if rf.OfJSONObject != nil || rf.OfJSONSchema != nil {
		t.Fatalf("expected no response format, got %#v", rf)
	}
}

func TestOpenAIResponseFormatUnsupportedProvider(t *testing.T) {
	req := &ChatCompletionRequest{JSONMode: true, JSONSchema: json.RawMessage(testSchema)}
	rf := openAIResponseFormat(req, responseFormatSupport{})
	if rf.OfJSONObject != nil || rf.OfJSONSchema != nil {
		t.Fatalf("expected no response format for MiniMax-style provider, got %#v", rf)
	}
}

func TestOpenAIResponseFormatSchemaWithoutSchemaSupport(t *testing.T) {
	req := &ChatCompletionRequest{JSONMode: true, JSONSchema: json.RawMessage(testSchema)}
	rf := openAIResponseFormat(req, responseFormatSupport{JSONObject: true})
	if rf.OfJSONSchema != nil {
		t.Fatal("did not expect json_schema on a provider without schema support")
	}
	if rf.OfJSONObject == nil {
		t.Fatal("expected json_object fallback")
	}
}

func TestOpenAIResponseFormatAnthropicNeverUsesJSONObject(t *testing.T) {
	rf := openAIResponseFormat(&ChatCompletionRequest{JSONMode: true}, responseFormatSupport{JSONSchema: true})
	if rf.OfJSONObject != nil || rf.OfJSONSchema != nil {
		t.Fatalf("Anthropic rejects json_object, expected no response format, got %#v", rf)
	}
}

func TestIsResponseFormatUnsupportedError(t *testing.T) {
	for _, msg := range []string{
		"400 Bad Request: response_format is not supported",
		"invalid json_object parameter",
		"json_schema is not supported by this model",
	} {
		if !IsResponseFormatUnsupportedError(errors.New(msg)) {
			t.Fatalf("expected %q to be detected as unsupported", msg)
		}
	}
	if IsResponseFormatUnsupportedError(errors.New("connection refused")) {
		t.Fatal("unrelated error must not trigger the fallback")
	}
	if IsResponseFormatUnsupportedError(nil) {
		t.Fatal("nil error must not trigger the fallback")
	}
}

func TestChatCompletionParamsMarshalResponseFormat(t *testing.T) {
	req := &ChatCompletionRequest{JSONMode: true, JSONSchema: json.RawMessage(testSchema)}
	params := openai.ChatCompletionNewParams{
		Model:          "test-model",
		ResponseFormat: openAIResponseFormat(req, responseFormatSupport{JSONObject: true, JSONSchema: true}),
	}
	data, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	for _, want := range []string{`"response_format"`, `"type":"json_schema"`, `"strict":true`} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %s in %s", want, got)
		}
	}
}

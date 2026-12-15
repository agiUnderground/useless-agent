package defaultengine

import (
	"context"
	"errors"
	"io"
	"reflect"
	"testing"

	"useless-agent/internal/llm"
)

type fakeLLMClient struct {
	responses   []string
	errors      []error
	calls       int
	stream      llm.ChatCompletionStream
	lastRequest *llm.ChatCompletionRequest
}

func (c *fakeLLMClient) Close() error { return nil }

func (c *fakeLLMClient) CreateChatCompletion(_ context.Context, req *llm.ChatCompletionRequest) (*llm.ChatCompletionResponse, error) {
	c.lastRequest = req
	if c.calls < len(c.errors) && c.errors[c.calls] != nil {
		err := c.errors[c.calls]
		c.calls++
		return nil, err
	}
	content := ""
	if c.calls < len(c.responses) {
		content = c.responses[c.calls]
	}
	c.calls++
	resp := &llm.ChatCompletionResponse{}
	resp.Choices = append(resp.Choices, struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}{})
	resp.Choices[0].Message.Content = content
	return resp, nil
}

func (c *fakeLLMClient) CreateChatCompletionStream(context.Context, *llm.ChatCompletionRequest) (llm.ChatCompletionStream, error) {
	if c.stream == nil {
		return nil, nil
	}
	return c.stream, nil
}

func (c *fakeLLMClient) EstimateTokensFromMessages([]llm.Message) *llm.TokenEstimate {
	return &llm.TokenEstimate{EstimatedTokens: 1}
}

type fakeLLMStream struct {
	content string
	done    bool
}

func (s *fakeLLMStream) Recv() (*llm.ChatCompletionStreamResponse, error) {
	if s.done {
		return nil, io.EOF
	}
	s.done = true
	resp := &llm.ChatCompletionStreamResponse{}
	resp.Choices = append(resp.Choices, struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
	}{})
	resp.Choices[0].Delta.Content = s.content
	return resp, nil
}

func (s *fakeLLMStream) Close() error { return nil }

// fakeFinalChunkStream simulates providers that send the last content chunk
// together with io.EOF.
type fakeFinalChunkStream struct {
	content string
	done    bool
}

func (s *fakeFinalChunkStream) Recv() (*llm.ChatCompletionStreamResponse, error) {
	if s.done {
		return nil, io.EOF
	}
	s.done = true
	resp := &llm.ChatCompletionStreamResponse{}
	resp.Choices = append(resp.Choices, struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
	}{})
	resp.Choices[0].Delta.Content = s.content
	return resp, io.EOF
}

func (s *fakeFinalChunkStream) Close() error { return nil }

type fakeErrorStream struct{ err error }

func (s *fakeErrorStream) Recv() (*llm.ChatCompletionStreamResponse, error) { return nil, s.err }
func (s *fakeErrorStream) Close() error                                     { return nil }

type fakeLLMAccess struct{ client *fakeLLMClient }

func (f fakeLLMAccess) Client(provider, model string) (llm.Client, string, error) {
	return f.client, "test-model", nil
}

func TestParseSubtasksJSONRawArray(t *testing.T) {
	got, err := parseSubtasksJSON(`[{"id":1,"description":"open menu"},{"id":2,"description":"click browser"}]`)
	if err != nil {
		t.Fatal(err)
	}
	want := []SubTask{{1, "open menu"}, {2, "click browser"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v want %#v", got, want)
	}
}

func TestParseSubtasksJSONFencedArray(t *testing.T) {
	content := "Here is the plan:\n```json\n[{\"id\":1,\"description\":\"a\"},{\"id\":2,\"description\":\"b\"}]\n```\nDone."
	got, err := parseSubtasksJSON(content)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Description != "a" || got[1].Description != "b" {
		t.Fatalf("got %#v", got)
	}
}

func TestParseSubtasksJSONWrappedObject(t *testing.T) {
	for _, key := range []string{"subtasks", "steps", "tasks"} {
		content := `{"` + key + `":[{"id":7,"description":"wrapped"}]}`
		got, err := parseSubtasksJSON(content)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].Id != 7 || got[0].Description != "wrapped" {
			t.Fatalf("key %s: got %#v", key, got)
		}
	}
}

func TestParseSubtasksJSONSingleObject(t *testing.T) {
	got, err := parseSubtasksJSON(`{"id":3,"description":"single"}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != (SubTask{3, "single"}) {
		t.Fatalf("got %#v", got)
	}
}

func TestParseSubtasksJSONBracketsAndBracesInStrings(t *testing.T) {
	content := `[{"id":1,"description":"click [Start] {menu}"},{"id":0,"description":"  "},{"description":"auto id"}]`
	got, err := parseSubtasksJSON(content)
	if err != nil {
		t.Fatal(err)
	}
	want := []SubTask{{1, "click [Start] {menu}"}, {2, "auto id"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v want %#v", got, want)
	}
}

func TestParseSubtasksJSONInvalid(t *testing.T) {
	if _, err := parseSubtasksJSON("not json at all"); err == nil {
		t.Fatal("expected error")
	}
}

func TestParseVerdictJSONRawObject(t *testing.T) {
	v, err := parseVerdictJSON(`{"isGoalAchieved":true,"description":"done","newPrompt":""}`)
	if err != nil {
		t.Fatal(err)
	}
	if !v.IsGoalAchieved || v.Description != "done" {
		t.Fatalf("got %#v", v)
	}
}

func TestParseVerdictJSONFencedObject(t *testing.T) {
	content := "```\n{\"isGoalAchieved\":false,\"description\":\"partial {not} done [yet]\",\"newPrompt\":\"continue\"}\n```"
	v, err := parseVerdictJSON(content)
	if err != nil {
		t.Fatal(err)
	}
	if v.IsGoalAchieved || v.NewPrompt != "continue" {
		t.Fatalf("got %#v", v)
	}
}

func TestParseVerdictJSONInvalid(t *testing.T) {
	if _, err := parseVerdictJSON("no object here"); err == nil {
		t.Fatal("expected error")
	}
}

func TestCreateJSONCompletionRetriesWhenContentIsEmpty(t *testing.T) {
	client := &fakeLLMClient{responses: []string{``, `{"isGoalAchieved":true,"description":"done","newPrompt":""}`}}
	access := fakeLLMAccess{client: client}

	content, err := createJSONCompletion(
		context.Background(),
		access,
		"test-provider",
		"test-model",
		"high",
		0.3,
		nil,
		[]llm.Message{{Role: llm.RoleUser, Content: "verify"}},
		func(int) {},
		"testVerdict",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if content == "" {
		t.Fatal("expected retry to return content")
	}
	if client.calls != 2 {
		t.Fatalf("expected 2 LLM calls (initial + retry), got %d", client.calls)
	}

	v, err := parseVerdictJSON(content)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if !v.IsGoalAchieved {
		t.Fatal("expected parsed verdict to be achieved")
	}
}

func TestCreateJSONCompletionDoesNotRetryWhenContentIsPresent(t *testing.T) {
	client := &fakeLLMClient{responses: []string{`{"isGoalAchieved":false,"description":"partial","newPrompt":"continue"}`}}
	access := fakeLLMAccess{client: client}

	content, err := createJSONCompletion(
		context.Background(),
		access,
		"test-provider",
		"test-model",
		"high",
		0.3,
		nil,
		[]llm.Message{{Role: llm.RoleUser, Content: "verify"}},
		func(int) {},
		"testVerdict",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if content == "" {
		t.Fatal("expected content")
	}
	if client.calls != 1 {
		t.Fatalf("expected 1 LLM call, got %d", client.calls)
	}
}

func TestCreateJSONCompletionRetriesOnErrorWithCompatibilityRequest(t *testing.T) {
	client := &fakeLLMClient{
		errors:    []error{errors.New("400 response_format rejected")},
		responses: []string{"", `{"isGoalAchieved":true,"description":"done","newPrompt":""}`},
	}
	access := fakeLLMAccess{client: client}

	content, err := createJSONCompletion(
		context.Background(),
		access,
		"test-provider",
		"test-model",
		"high",
		0.3,
		verdictSchema,
		[]llm.Message{{Role: llm.RoleUser, Content: "verify"}},
		func(int) {},
		"testVerdict",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client.calls != 2 {
		t.Fatalf("expected 2 LLM calls (initial + compatibility retry), got %d", client.calls)
	}
	if client.lastRequest.JSONMode {
		t.Fatal("compatibility retry must not use response_format")
	}
	v, err := parseVerdictJSON(content)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if !v.IsGoalAchieved {
		t.Fatal("expected parsed verdict to be achieved")
	}
}

func TestParseActionsJSONArray(t *testing.T) {
	actions, err := parseActionsJSON(`[{"i":1,"a":"mm","x":10,"y":20},{"i":2,"a":"st"}]`)
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 2 || actions[0].Code != "mm" || actions[1].Code != "st" {
		t.Fatalf("got %#v", actions)
	}
}

func TestParseActionsJSONWrappedObject(t *testing.T) {
	actions, err := parseActionsJSON(`{"actions":[{"i":1,"a":"mm","x":10,"y":20},{"i":2,"a":"st"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 2 || actions[0].X != 10 || actions[1].Code != "st" {
		t.Fatalf("got %#v", actions)
	}
}

func TestParseActionsJSONSingleWrappedAction(t *testing.T) {
	actions, err := parseActionsJSON(`{"action":{"i":1,"a":"cl","x":5,"y":6}}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Code != "cl" {
		t.Fatalf("got %#v", actions)
	}
}

func TestParseActionsJSONEmpty(t *testing.T) {
	if _, err := parseActionsJSON(""); err == nil {
		t.Fatal("expected error for empty response")
	}
}

func TestParseActionsJSONFenceOnly(t *testing.T) {
	for _, content := range []string{"```", "```json", "```json\n"} {
		if _, err := parseActionsJSON(content); err == nil {
			t.Fatalf("expected error for fence-only response %q", content)
		}
	}
}

func TestParseActionsJSONDropsActionWithoutCode(t *testing.T) {
	actions, err := parseActionsJSON(`[{"i":1},{"i":2,"a":"st"}]`)
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || actions[0].Code != "st" {
		t.Fatalf("got %#v", actions)
	}
}

func TestSendMessageToLLMRetriesWhenStreamIsEmpty(t *testing.T) {
	client := &fakeLLMClient{
		stream:    &fakeLLMStream{content: ""},
		responses: []string{`[{"i":1,"a":"st"}]`},
	}
	access := fakeLLMAccess{client: client}

	actions, actionsJSON, err := sendMessageToLLM(
		context.Background(), access, "test-provider", "test-model", "high",
		"", "open the menu", "", "", "", "", 1, "", "", "", "", "{}", func(int) {},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(actions) != 1 || actions[0].Code != "st" {
		t.Fatalf("got %#v (json %s)", actions, actionsJSON)
	}
	if client.calls != 1 {
		t.Fatalf("expected 1 non-streaming retry call, got %d", client.calls)
	}
}

func TestSendMessageToLLMParsesWrappedActionsFromStream(t *testing.T) {
	client := &fakeLLMClient{
		stream: &fakeLLMStream{content: `{"actions":[{"i":1,"a":"mm","x":10,"y":20},{"i":2,"a":"st"}]}`},
	}
	access := fakeLLMAccess{client: client}

	actions, _, err := sendMessageToLLM(
		context.Background(), access, "test-provider", "test-model", "high",
		"", "open the menu", "", "", "", "", 1, "", "", "", "", "{}", func(int) {},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(actions) != 2 || actions[0].Code != "mm" || actions[1].Code != "st" {
		t.Fatalf("got %#v", actions)
	}
	if client.calls != 0 {
		t.Fatalf("expected no non-streaming calls, got %d", client.calls)
	}
}

func TestSendMessageToLLMRetriesWithCorrectionWhenStreamHasNoJSON(t *testing.T) {
	client := &fakeLLMClient{
		stream:    &fakeLLMStream{content: "```"},
		responses: []string{`[{"i":1,"a":"st"}]`},
	}
	access := fakeLLMAccess{client: client}

	actions, _, err := sendMessageToLLM(
		context.Background(), access, "test-provider", "test-model", "high",
		"", "open the menu", "", "", "", "", 1, "", "", "", "", "{}", func(int) {},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(actions) != 1 || actions[0].Code != "st" {
		t.Fatalf("got %#v", actions)
	}
	if client.lastRequest == nil {
		t.Fatal("expected a retry request")
	}
	if client.lastRequest.JSONMode {
		t.Fatal("retry must not use response_format")
	}
	if len(client.lastRequest.Messages) != 4 {
		t.Fatalf("expected system+user+assistant+user correction, got %d messages", len(client.lastRequest.Messages))
	}
	if client.lastRequest.Messages[2].Role != llm.RoleAssistant || client.lastRequest.Messages[3].Role != llm.RoleUser {
		t.Fatalf("unexpected correction roles: %s, %s", client.lastRequest.Messages[2].Role, client.lastRequest.Messages[3].Role)
	}
}

func TestSendMessageToLLMKeepsContentFromFinalEOFChunk(t *testing.T) {
	client := &fakeLLMClient{
		stream: &fakeFinalChunkStream{content: `[{"i":1,"a":"st"}]`},
	}
	access := fakeLLMAccess{client: client}

	actions, _, err := sendMessageToLLM(
		context.Background(), access, "test-provider", "test-model", "high",
		"", "open the menu", "", "", "", "", 1, "", "", "", "", "{}", func(int) {},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(actions) != 1 || actions[0].Code != "st" {
		t.Fatalf("got %#v", actions)
	}
	if client.calls != 0 {
		t.Fatalf("expected no retry, got %d non-streaming calls", client.calls)
	}
}

func TestSendMessageToLLMRetriesOnAnyStreamError(t *testing.T) {
	client := &fakeLLMClient{
		stream:    &fakeErrorStream{err: errors.New("500 upstream unavailable")},
		responses: []string{`[{"i":1,"a":"st"}]`},
	}
	access := fakeLLMAccess{client: client}

	actions, _, err := sendMessageToLLM(
		context.Background(), access, "test-provider", "test-model", "high",
		"", "open the menu", "", "", "", "", 1, "", "", "", "", "{}", func(int) {},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(actions) != 1 || actions[0].Code != "st" {
		t.Fatalf("got %#v", actions)
	}
	if client.lastRequest == nil {
		t.Fatal("expected a compatibility retry request")
	}
	if client.lastRequest.JSONMode {
		t.Fatal("compatibility retry must not use response_format")
	}
	if client.lastRequest.PresencePenalty != 0 {
		t.Fatalf("compatibility retry must drop presence penalty, got %v", client.lastRequest.PresencePenalty)
	}
	if client.lastRequest.Temperature != 0 {
		t.Fatalf("compatibility retry must omit temperature, got %v", client.lastRequest.Temperature)
	}
	if client.lastRequest.MaxTokens > 4096 {
		t.Fatalf("compatibility retry must stay within a 4k completion budget, got %d", client.lastRequest.MaxTokens)
	}
}

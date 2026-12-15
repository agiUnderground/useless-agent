package defaultengine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	actionpkg "useless-agent/internal/action"
	executionengine "useless-agent/internal/execution-engine"
	"useless-agent/internal/llm"
)

// Verdict represents goal achievement verdict
type Verdict struct {
	IsGoalAchieved bool   `json:"isGoalAchieved"`
	Description    string `json:"description"`
	NewPrompt      string `json:"newPrompt"`
}

// maxJSONResponseTokens leaves room for reasoning models whose hidden
// reasoning counts against the completion token budget.
const maxJSONResponseTokens = 8192

// Strict JSON schemas used with providers that support native structured
// output. They follow the strict-mode rules: every property is required and
// additionalProperties is false, so they can be sent to OpenAI, Anthropic and
// Gemini without modification.
var (
	verdictSchema = json.RawMessage(`{
		"type": "object",
		"properties": {
			"isGoalAchieved": {"type": "boolean"},
			"description": {"type": "string"},
			"newPrompt": {"type": "string"}
		},
		"required": ["isGoalAchieved", "description", "newPrompt"],
		"additionalProperties": false
	}`)

	subtasksSchema = json.RawMessage(`{
		"type": "object",
		"properties": {
			"subtasks": {
				"type": "array",
				"items": {
					"type": "object",
					"properties": {
						"id": {"type": "integer"},
						"description": {"type": "string"}
					},
					"required": ["id", "description"],
					"additionalProperties": false
				}
			}
		},
		"required": ["subtasks"],
		"additionalProperties": false
	}`)

	actionsSchema = json.RawMessage(`{
		"type": "object",
		"properties": {
			"actions": {
				"type": "array",
				"items": {
					"type": "object",
					"properties": {
						"i": {"type": ["integer", "null"]},
						"a": {"type": "string"},
						"x": {"type": ["integer", "null"]},
						"y": {"type": ["integer", "null"]},
						"d": {"type": ["number", "null"]},
						"t": {"type": ["string", "null"]},
						"k": {"type": ["string", "null"]},
						"r": {"type": ["array", "null"], "items": {"type": "integer"}},
						"n": {"type": ["integer", "null"]}
					},
					"required": ["i", "a", "x", "y", "d", "t", "k", "r", "n"],
					"additionalProperties": false
				}
			}
		},
		"required": ["actions"],
		"additionalProperties": false
	}`)
)

// createJSONCompletion performs a non-streaming JSON completion. If the first
// response has empty content (for example because a reasoning model consumed
// the whole budget on hidden reasoning), it retries once with thinking
// disabled and a stricter JSON instruction. When schema is non-nil it is sent
// to providers that support strict structured output.
// transientRetryDelays are the waits before retrying an LLM request that failed
// for a transient reason (DNS lookup failure, dropped connection, rate limit,
// 5xx). A blip of the resolver must not fail the whole task.
var transientRetryDelays = []time.Duration{time.Second, 3 * time.Second, 8 * time.Second}

// transientStatusRe matches the HTTP status of an API error as stringified by
// the client: POST "https://...": 503 Service Unavailable.
var transientStatusRe = regexp.MustCompile(`"\s*:\s*(429|500|502|503|504)\b`)

// isTransientLLMError reports whether err is a transient network or provider
// failure that is worth retrying with the same request. Request-shape problems
// (400, 401, 403, 404), cancellations and exhausted deadlines are not retried.
func isTransientLLMError(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return true // "server misbehaving" (SERVFAIL), lookup timeouts, no such host
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	for _, e := range []error{io.EOF, io.ErrUnexpectedEOF, syscall.ECONNRESET, syscall.ECONNREFUSED, syscall.EPIPE, syscall.EHOSTUNREACH, syscall.ENETUNREACH} {
		if errors.Is(err, e) {
			return true
		}
	}
	msg := strings.ToLower(err.Error())
	for _, s := range []string{"connection reset", "connection refused", "broken pipe", "unexpected eof", "server misbehaving", "no such host", "temporarily unavailable", "network is unreachable", "tls handshake"} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return transientStatusRe.FindString(err.Error()) != ""
}

// withTransientRetry calls fn and, while it fails with a transient error,
// retries it after increasing delays (stopping if ctx ends). It returns the
// last result and error.
func withTransientRetry[T any](ctx context.Context, label string, fn func() (T, error)) (T, error) {
	var zero T
	for attempt := 0; ; attempt++ {
		res, err := fn()
		if err == nil || !isTransientLLMError(err) || attempt >= len(transientRetryDelays) {
			return res, err
		}
		delay := transientRetryDelays[attempt]
		log.Printf("LLM request for %s hit a transient error (%v); retrying in %s (attempt %d/%d)", label, err, delay, attempt+1, len(transientRetryDelays))
		select {
		case <-ctx.Done():
			return zero, ctx.Err()
		case <-time.After(delay):
		}
	}
}

func createJSONCompletion(ctx context.Context, llmAccess executionengine.LLM, providerName, modelName, thinkingLevel string, temperature float64, schema json.RawMessage, messages []llm.Message, addTokensAndSendUpdate func(int), label string) (string, error) {
	client, model, err := llmAccess.Client(providerName, modelName)
	if err != nil {
		log.Printf("LLM client not available (%s/%s): %v", providerName, modelName, err)
		return "", err
	}

	estimate := client.EstimateTokensFromMessages(messages)
	fmt.Printf("Estimated total tokens[%s][input]: %d\n", label, estimate.EstimatedTokens)
	addTokensAndSendUpdate(estimate.EstimatedTokens)

	compat := false
	resp, err := withTransientRetry(ctx, label, func() (*llm.ChatCompletionResponse, error) {
		return client.CreateChatCompletion(ctx, &llm.ChatCompletionRequest{
			Model:         model,
			Temperature:   temperature,
			MaxTokens:     maxJSONResponseTokens,
			Messages:      messages,
			Stream:        false,
			JSONMode:      true,
			JSONSchema:    schema,
			ThinkingLevel: thinkingLevel,
		})
	})
	if err != nil {
		// Retry once with a maximally compatible request: no structured
		// output, no temperature and a smaller completion budget. This covers
		// providers/models that reject response_format or optional parameters.
		log.Printf("LLM completion failed for %s (%v); retrying with a compatibility request", label, err)
		compat = true
		resp, err = withTransientRetry(ctx, label+" (compatibility request)", func() (*llm.ChatCompletionResponse, error) {
			return client.CreateChatCompletion(ctx, &llm.ChatCompletionRequest{
				Model:         model,
				MaxTokens:     4096,
				Messages:      messages,
				Stream:        false,
				JSONMode:      false,
				ThinkingLevel: "",
			})
		})
		if err != nil {
			return "", err
		}
	}
	if len(resp.Choices) == 0 {
		return "", errors.New("LLM returned no choices")
	}
	if content := strings.TrimSpace(resp.Choices[0].Message.Content); content != "" {
		return content, nil
	}

	// Retry once without thinking; some reasoning models return empty content
	// when hidden reasoning exhausts max_tokens.
	log.Printf("LLM returned empty content for %s; retrying without thinking", label)
	retryMessages := make([]llm.Message, len(messages))
	copy(retryMessages, messages)
	if len(retryMessages) > 0 && retryMessages[0].Role == llm.RoleSystem {
		retryMessages[0].Content += " Return only the JSON object, with no reasoning or extra text."
	}
	retryEstimate := client.EstimateTokensFromMessages(retryMessages)
	addTokensAndSendUpdate(retryEstimate.EstimatedTokens)

	if compat {
		resp, err = client.CreateChatCompletion(ctx, &llm.ChatCompletionRequest{
			Model:         model,
			MaxTokens:     4096,
			Messages:      retryMessages,
			Stream:        false,
			JSONMode:      false,
			ThinkingLevel: "",
		})
	} else {
		resp, err = client.CreateChatCompletion(ctx, &llm.ChatCompletionRequest{
			Model:         model,
			Temperature:   0, // omit: some reasoning models reject non-default temperature
			MaxTokens:     maxJSONResponseTokens,
			Messages:      retryMessages,
			Stream:        false,
			JSONMode:      true,
			JSONSchema:    schema,
			ThinkingLevel: "",
		})
	}
	if err != nil {
		return "", err
	}
	if len(resp.Choices) == 0 {
		return "", errors.New("LLM returned no choices")
	}
	return strings.TrimSpace(resp.Choices[0].Message.Content), nil
}

// breakGoalIntoSubtasks breaks down a goal into smaller subtasks.
func breakGoalIntoSubtasks(ctx context.Context, llmAccess executionengine.LLM, providerName, modelName, thinkingLevel, goal string, addTokensAndSendUpdate func(int)) ([]SubTask, error) {
	messages := []llm.Message{
		{
			Role:    llm.RoleSystem,
			Content: `Output only valid JSON. Return a JSON array of objects with this exact structure: [{"id": int, "description": string}]. Always return an array, even if there is only one task.`,
		},
		{
			Role:    llm.RoleUser,
			Content: `Environment: Linux desktop (X11, any desktop environment or window manager). Break down the user's goal into small, easily verifiable steps. Do not split very simple goals (for example, "press alt + F4 hotkeys"). Return a JSON array, not a single object. Example: [{"id": 1, "description": "click on applications menu button"}, {"id": 2, "description": "click on 'web browser' submenu or similar (e.g. 'internet' -> 'firefox')"}, {"id": 3, "description": "move cursor to the middle of Firefox header"}, {"id": 4, "description": "drag firefox window by header to the left side of the screen"}]. Goal: ` + goal,
		},
	}

	content, err := createJSONCompletion(ctx, llmAccess, providerName, modelName, thinkingLevel, 0.5, subtasksSchema, messages, addTokensAndSendUpdate, "breakGoalIntoSubtasks")
	if err != nil {
		log.Printf("Failed to create LLM completion for subtask breakdown: %v", err)
		return nil, err
	}

	subtasks, err := parseSubtasksJSON(content)
	if err != nil {
		log.Printf("failed to parse subtasks JSON: %v; using goal as fallback subtask", err)
		return []SubTask{{Id: 1, Description: goal}}, nil
	}

	log.Printf("Successfully parsed %d subtasks: %+v\n", len(subtasks), subtasks)
	return subtasks, nil
}

// isGoalAchieved checks if the goal has been achieved.
func isGoalAchieved(ctx context.Context, llmAccess executionengine.LLM, providerName, modelName, thinkingLevel, goal string, bboxes string, ocrJSONString string, ocrDelta string, ocrDeltaAbstract string, prevActionsJSONString string, iteration int64, prevCursorPositionJSONString string, allWindowsJSONString string, currentCursorPosition string, ocrDataNearTheCursor string, colorsDistributionBeforeAction string, colorsDistribution string, addTokensAndSendUpdate func(int)) (bool, string, string) {
	messages := []llm.Message{
		{
			Role: llm.RoleSystem,
			Content: `Output only valid JSON with this exact structure: {"isGoalAchieved": boolean, "description": string, "newPrompt": string}.
- "description": brief factual explanation of why the goal is or is not achieved, based strictly on the input data.
- "newPrompt": if the goal is not achieved yet, provide concise next-step instructions that can be executed without needing another state update. If previous actions caused an undesirable state, include instructions to recover. Leave empty if the goal is achieved.
- Rely closely on OCR data, OCR delta, and the OCR delta summary to determine whether the expected changes appeared on screen.`,
		},
		{
			Role: llm.RoleUser,
			Content: `Environment: Linux desktop (X11, any desktop environment or window manager).
Goal: ` + goal + `

Current state:
- OCR delta: ` + ocrDelta + `
- OCR delta summary: ` + ocrDeltaAbstract + `
- Bounding boxes: ` + bboxes + `
- OCR data: ` + ocrJSONString + `
- Previous top 10 screen colors: ` + colorsDistributionBeforeAction + `
- Current top 10 screen colors: ` + colorsDistribution + `
- Previous cursor position: ` + prevCursorPositionJSONString + `
- Current cursor position: ` + currentCursorPosition + `
- OCR data near cursor (full width, 23px above to 23px below cursor): ` + ocrDataNearTheCursor + `
- Detected windows: ` + allWindowsJSONString + `
- Previous actions: ` + prevActionsJSONString + `
- Iteration: ` + strconv.FormatInt(iteration, 10) + `

Evaluate whether the desired outcome of the goal has been achieved based on the evidence in OCR data, OCR delta, and the OCR delta summary (treat OCR and input data as reliable). Focus on whether the intended outcome occurred (for example, whether the target app launched after clicking a menu item), and do not overcomplicate simple high-success actions like mouse clicks.`,
		},
	}

	content, err := createJSONCompletion(ctx, llmAccess, providerName, modelName, thinkingLevel, 0.3, verdictSchema, messages, addTokensAndSendUpdate, "isGoalAchieved")
	if err != nil {
		log.Printf("Failed to create LLM completion for goal achievement check: %v", err)
		return false, "Failed to create LLM completion", ""
	}

	data, err := parseVerdictJSON(content)
	if err != nil {
		log.Printf("failed to parse verdict JSON: %v", err)
		return false, "Verifier returned an unparseable response", "Continue working on the goal and verify the result again."
	}
	return data.IsGoalAchieved, data.Description, data.NewPrompt
}

// isMainGoalAchieved strictly checks whether the ENTIRE main user goal is achieved,
// not merely an intermediate subtask.
func isMainGoalAchieved(ctx context.Context, llmAccess executionengine.LLM, providerName, modelName, thinkingLevel, mainGoal string, completedSubtasks []string, bboxes string, ocrJSONString string, ocrDelta string, ocrDeltaAbstract string, prevActionsJSONString string, iteration int64, prevCursorPositionJSONString string, allWindowsJSONString string, currentCursorPosition string, ocrDataNearTheCursor string, colorsDistributionBeforeAction string, colorsDistribution string, addTokensAndSendUpdate func(int)) (bool, string, string) {
	messages := []llm.Message{
		{
			Role: llm.RoleSystem,
			Content: `Output only valid JSON with this exact structure: {"isGoalAchieved": boolean, "description": string, "newPrompt": string}.
- "isGoalAchieved" must be true ONLY if the ENTIRE main user goal is fully achieved, verified from the current screen state.
- WARNING: Do NOT set "isGoalAchieved": true merely because one intermediate subtask or step succeeded while the overall main goal remains unfinished. A partially completed plan means the main goal is NOT achieved.
- "description": factual explanation of which parts of the main goal are already satisfied and which parts are still missing.
- "newPrompt": if the main goal is not fully achieved, provide concise instructions for the missing work; leave empty if fully achieved.
- Base the verdict strictly on the current screen evidence: OCR data, OCR delta, windows, colors, cursor position and previous actions.`,
		},
		{
			Role: llm.RoleUser,
			Content: `Environment: Linux desktop (X11, any desktop environment or window manager).
Main goal: ` + mainGoal + `
Completed subtasks (may be only part of the main goal): ` + strconv.Quote(strings.Join(completedSubtasks, "\n")) + `

Current state:
- OCR delta: ` + ocrDelta + `
- OCR delta summary: ` + ocrDeltaAbstract + `
- Bounding boxes: ` + bboxes + `
- OCR data: ` + ocrJSONString + `
- Previous top 10 screen colors: ` + colorsDistributionBeforeAction + `
- Current top 10 screen colors: ` + colorsDistribution + `
- Previous cursor position: ` + prevCursorPositionJSONString + `
- Current cursor position: ` + currentCursorPosition + `
- OCR data near cursor (full width, 23px above to 23px below cursor): ` + ocrDataNearTheCursor + `
- Detected windows: ` + allWindowsJSONString + `
- Previous actions: ` + prevActionsJSONString + `
- Iteration: ` + strconv.FormatInt(iteration, 10) + `

Strictly evaluate whether the ENTIRE main user goal is completely achieved from the current screen state. Completed subtasks are evidence, not proof of completion.`,
		},
	}

	content, err := createJSONCompletion(ctx, llmAccess, providerName, modelName, thinkingLevel, 0.3, verdictSchema, messages, addTokensAndSendUpdate, "isMainGoalAchieved")
	if err != nil {
		log.Printf("Failed to create LLM completion for main goal achievement check: %v", err)
		return false, "Failed to create LLM completion", ""
	}

	data, err := parseVerdictJSON(content)
	if err != nil {
		log.Printf("failed to parse main goal verdict JSON: %v", err)
		return false, "Verifier returned an unparseable response", "Continue working on the main goal and verify the result again."
	}
	return data.IsGoalAchieved, data.Description, data.NewPrompt
}

// replanSubtasks generates the remaining subtasks needed to finish the main goal.
func replanSubtasks(ctx context.Context, llmAccess executionengine.LLM, providerName, modelName, thinkingLevel, mainGoal string, completedSubtasks []string, verifierFeedback string, ocrJSONString string, windowsJSONString string, addTokensAndSendUpdate func(int)) ([]SubTask, error) {
	messages := []llm.Message{
		{
			Role:    llm.RoleSystem,
			Content: `Output only valid JSON. Return a JSON array of remaining subtasks with this exact structure: [{"id": int, "description": string}]. Only include concrete subtasks that are still needed to finish the main goal; return an empty array if nothing remains.`,
		},
		{
			Role: llm.RoleUser,
			Content: `Environment: Linux desktop (X11, any desktop environment or window manager).
Main goal: ` + mainGoal + `
Already completed subtasks: ` + strconv.Quote(strings.Join(completedSubtasks, "\n")) + `
Verifier feedback about what is still missing: ` + verifierFeedback + `

Current screen state:
- OCR data: ` + ocrJSONString + `
- Detected windows: ` + windowsJSONString + `

Plan only the remaining concrete subtasks required to finish the main goal. Do not repeat completed subtasks unless the verifier feedback says a previous step must be recovered or redone.`,
		},
	}

	content, err := createJSONCompletion(ctx, llmAccess, providerName, modelName, thinkingLevel, 0.4, subtasksSchema, messages, addTokensAndSendUpdate, "replanSubtasks")
	if err != nil {
		log.Printf("Failed to create LLM completion for subtask replanning: %v", err)
		return nil, err
	}

	subtasks, err := parseSubtasksJSON(content)
	if err != nil {
		return nil, fmt.Errorf("failed to parse replanned subtasks JSON: %w", err)
	}
	return subtasks, nil
}

// Helper functions

// extractJSONFromMarkdown extracts JSON blocks (arrays or objects) from content.
// It respects string boundaries and escapes, and handles fenced markdown blocks.
func extractJSONFromMarkdown(content string) []string {
	var jsonStrings []string
	lines := strings.Split(content, "\n")
	inJSONBlock := false
	var currentJSON strings.Builder

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !inJSONBlock && (strings.HasPrefix(trimmed, "```json") || strings.EqualFold(trimmed, "```")) {
			inJSONBlock = true
			continue
		}
		if inJSONBlock && strings.HasPrefix(trimmed, "```") {
			inJSONBlock = false
			jsonStr := strings.TrimSpace(currentJSON.String())
			if jsonStr != "" {
				jsonStrings = append(jsonStrings, jsonStr)
			}
			currentJSON.Reset()
			continue
		}
		if inJSONBlock {
			currentJSON.WriteString(line)
			currentJSON.WriteString("\n")
		}
	}

	if len(jsonStrings) > 0 {
		return jsonStrings
	}

	// Find the first complete JSON value (object or array) anywhere in the content.
	if s := scanJSONValue(content); s != "" {
		jsonStrings = append(jsonStrings, s)
	}
	return jsonStrings
}

// scanJSONValue returns the first balanced JSON object or array starting at or after from,
// ignoring braces/brackets inside strings.
func scanJSONValue(content string) string {
	for i := 0; i < len(content); i++ {
		c := content[i]
		if c != '{' && c != '[' {
			continue
		}
		depth := 0
		inString := false
		escaped := false
		for j := i; j < len(content); j++ {
			ch := content[j]
			if inString {
				if escaped {
					escaped = false
				} else if ch == '\\' {
					escaped = true
				} else if ch == '"' {
					inString = false
				}
				continue
			}
			switch ch {
			case '"':
				inString = true
			case '{', '[':
				depth++
			case '}', ']':
				depth--
				if depth == 0 {
					return content[i : j+1]
				}
			}
		}
		// Unbalanced; try next opening char.
	}
	return ""
}

func extractFirstJSONObject(content string) string {
	for i := 0; i < len(content); i++ {
		if content[i] != '{' {
			continue
		}
		if s := scanBalanced(content[i:], '{', '}', '[', ']'); s != "" {
			return s
		}
	}
	return ""
}

// scanBalanced returns the balanced value starting at s[0], or "" if unbalanced.
func scanBalanced(s string, open, close, otherOpen, otherClose byte) string {
	depth := 0
	inString := false
	escaped := false
	for j := 0; j < len(s); j++ {
		ch := s[j]
		if inString {
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inString = false
			}
			continue
		}
		switch ch {
		case '"':
			inString = true
		case open, otherOpen:
			depth++
		case close, otherClose:
			depth--
			if depth == 0 {
				return s[:j+1]
			}
		}
	}
	return ""
}

func cleanJSONString(jsonStr string) string {
	// Remove any non-JSON content before and after the first complete JSON value.
	return scanJSONValue(jsonStr)
}

// parseSubtasksJSON parses subtasks from an array, a wrapped object, or a single object.
func parseSubtasksJSON(content string) ([]SubTask, error) {
	s := content
	if len(s) > 0 && (s[0] == '"' || s[0] == ' ' || s[0] == '\t' || s[0] == '\n' || s[0] == '\r') {
		var raw string
		if err := json.Unmarshal([]byte(s), &raw); err == nil {
			s = raw
		}
	}
	if extracted := scanJSONValue(s); extracted != "" {
		s = extracted
	} else {
		s = strings.TrimSpace(s)
	}

	var subtasks []SubTask
	if err := json.Unmarshal([]byte(s), &subtasks); err == nil {
		return normalizeSubtasks(subtasks), nil
	}

	type wrapped struct {
		Subtasks []SubTask `json:"subtasks"`
		Steps    []SubTask `json:"steps"`
		Tasks    []SubTask `json:"tasks"`
	}
	var w wrapped
	if err := json.Unmarshal([]byte(s), &w); err == nil {
		if len(w.Subtasks) > 0 {
			return normalizeSubtasks(w.Subtasks), nil
		}
		if len(w.Steps) > 0 {
			return normalizeSubtasks(w.Steps), nil
		}
		if len(w.Tasks) > 0 {
			return normalizeSubtasks(w.Tasks), nil
		}
	}

	var single SubTask
	if err := json.Unmarshal([]byte(s), &single); err == nil {
		return normalizeSubtasks([]SubTask{single}), nil
	}

	return nil, fmt.Errorf("no valid subtasks JSON found in: %s", truncateForLog(content, 200))
}

func normalizeSubtasks(subtasks []SubTask) []SubTask {
	result := make([]SubTask, 0, len(subtasks))
	for _, st := range subtasks {
		st.Description = strings.TrimSpace(st.Description)
		if st.Description == "" {
			continue
		}
		if st.Id <= 0 {
			st.Id = len(result) + 1
		}
		result = append(result, st)
	}
	return result
}

func parseVerdictJSON(content string) (Verdict, error) {
	s := extractFirstJSONObject(content)
	if s == "" {
		if strings.TrimSpace(content) == "" {
			return Verdict{}, errors.New("verdict response was empty")
		}
		return Verdict{}, fmt.Errorf("no valid JSON object found in verdict response: %s", truncateForLog(content, 200))
	}
	var v Verdict
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return Verdict{}, fmt.Errorf("failed to unmarshal verdict JSON: %w", err)
	}
	return v, nil
}

func truncateForLog(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// sendMessageToLLM sends a message to the LLM and returns actions to execute.
func sendMessageToLLM(ctx context.Context, llmAccess executionengine.LLM, providerName string, modelName string, thinkingLevel string, artifactsDir string, prompt string, bboxes string, ocrContext string, ocrDelta string, prevExecutedCommands string, iteration int64, prevCursorPosJSONString string, allWindowsJSONString string, x11WindowsData string, colorsDistribution string, cursorPositionJSON string, addTokensAndSendUpdate func(int)) (actionsToExecute []actionpkg.Action, actionsJSONStringReturn string, err error) {
	// Check if context is nil, use background context if it is
	if ctx == nil {
		log.Println("Warning: nil context provided to sendMessageToLLM, using background context")
		ctx = context.Background()
	}

	client, model, err := llmAccess.Client(providerName, modelName)
	if err != nil {
		log.Printf("Failed to get LLM client (%s/%s): %v", providerName, modelName, err)
		return []actionpkg.Action{}, "", err
	}

	cursorPosition := cursorPositionJSON
	iterationString := strconv.FormatInt(iteration, 10)

	log.Println("====================================================")
	log.Println("===================LLM INPUT========================")
	log.Println("====================================================")
	log.Println("model:", model)
	log.Println("prompt:", prompt)
	log.Println("cursorPosition:", cursorPosition)
	log.Println("ocrContext:", ocrContext)
	log.Println("ocrDelta:", ocrDelta)
	log.Println("allWindowsJSONString:", allWindowsJSONString)
	log.Println("prevExecutedCommands:", prevExecutedCommands)
	log.Println("iteration:", iterationString)
	log.Println("====================================================")
	log.Println("=================LLM INPUT END=====================")
	log.Println("====================================================")

	artifactsNote := ""
	if artifactsDir != "" {
		artifactsNote = " Persistent artifacts directory for this task is: " + artifactsDir + " (if the task produces or asks to save any files, binaries, screenshots, or outputs, save them there)."
	}

	// Create messages using our generic types
	messages := []llm.Message{
		{
			Role: llm.RoleSystem,
			Content: `Analyze the input data (OCR text, bounding boxes, cursor position, window state, and previously executed actions) and return a valid compact JSON array of actions to advance and complete the task.
- Issue the 'st' (stopIteration) action as soon as the goal is achieved.
- The 'w' (wait) action only pauses; it never signals completion. If the current subtask is complete, include 'st' in the same response.
- If the subtask is already complete and no actions are needed, return exactly [{"i":1,"a":"st"}].
- Use keyboard shortcuts/hotkeys when appropriate.
- Check ocrDelta and current screen state on every iteration to verify whether the previous step succeeded. Do not repeat already completed steps (for example, if the applications menu is already open, proceed to launch the app instead of opening the menu again).
- If the screen state already shows evidence that the goal is achieved (such as the target application window or its text being visible), issue 'st'.
- Never issue identical actions consecutively more than 5 times.
- Before interacting with a UI or web element (such as typing into a URL bar), move the cursor to the center of that element using its OCR or bounding box coordinates.` + artifactsNote,
		},
		{
			Role: llm.RoleUser,
			Content: `Environment: Linux desktop (X11, any desktop environment or window manager), 1920x1080 screen. Prefer neovim for writing or editing files and tmux when working with two or more files.

Screen state:
- Bounding boxes: ` + bboxes + `
- OCR results: ` + ocrContext + `
- OCR delta (change from previous iteration): ` + ocrDelta + `
- Top 10 screen colors: ` + colorsDistribution + `
- Previous cursor position: ` + prevCursorPosJSONString + `
- Current cursor position: ` + cursorPosition + `
- OCR-detected windows: ` + allWindowsJSONString + `
- X11-detected windows: ` + x11WindowsData + `
- Iteration: ` + iterationString + `
- Previously executed commands: ` + prevExecutedCommands + `

If previously executed commands contain repeated identical actions, adjust your approach (for example, move the cursor to a slightly different position).

` + actionpkg.DefaultRegistry().PromptSpec() + `

Rules:
- Use 'rp' (repeat) when repeating identical prior actions (range must reference earlier sequence IDs).
- Click slightly inside UI elements rather than on their borders.
- Do not produce unnecessary actions.
- On every iteration, analyze ocrDelta; if and only if the goal is achieved, issue 'st' (stopIteration).
- Always return a valid JSON array (even for a single action), with no comments or extra text.
- End with the 'st' action as soon as the current subtask is complete; do not end a response with only wait ('w') actions.

Current task:
` + prompt + `

Analyze the current state and previously executed actions, then produce the next sequence of actions to achieve the goal. If the goal is already achieved, issue the 'st' (stopIteration) action.`,
		},
	}

	// Estimate tokens
	estimate := client.EstimateTokensFromMessages(messages)
	fmt.Printf("Estimated total tokens[main llm input func][input]: %d\n", estimate.EstimatedTokens)
	addTokensAndSendUpdate(estimate.EstimatedTokens)

	fmt.Println("\nCreating streaming chat completion...")

	// Create streaming request
	req := &llm.ChatCompletionRequest{
		Model:           model,
		Temperature:     0.5,
		PresencePenalty: 0.3,
		MaxTokens:       8192,
		Messages:        messages,
		Stream:          true,
		JSONMode:        true,
		JSONSchema:      actionsSchema,
		ThinkingLevel:   thinkingLevel,
	}

	fullResponseMessage, err := streamActionsContent(ctx, client, req, messages, addTokensAndSendUpdate)
	if err != nil {
		if ctx.Err() == context.Canceled {
			log.Printf("LLM stream canceled for task")
			return []actionpkg.Action{}, "", errors.New("LLM request canceled by user")
		}
		log.Printf("Failed to get LLM response: %v", err)
		return []actionpkg.Action{}, "", fmt.Errorf("failed to send message to LLM: %w", err)
	}

	// Extract JSON
	fmt.Println("\nFULL RESPONSE MESSAGE:", fullResponseMessage)

	actions, err := parseActionsJSON(fullResponseMessage)
	if err != nil {
		fmt.Println("No valid actions found in response, error:", err)
		return []actionpkg.Action{}, "", err
	}

	// Set actionsJSONStringReturn (compact JSON for subsequent LLM iterations)
	actionsJSONBytes, _ := json.Marshal(actions)
	actionsJSONStringReturn = string(actionsJSONBytes)

	// Sort actions by sequence ID
	sort.Slice(actions, func(i, j int) bool {
		return actions[i].Seq < actions[j].Seq
	})

	log.Printf("Successfully parsed %d actions from LLM response:", len(actions))
	for i, act := range actions {
		log.Printf("  %d. %s", i+1, actionpkg.FormatVerbose(act))
	}

	return actions, actionsJSONStringReturn, nil
}

// streamActionsContent performs the streaming action request. If the provider
// rejects response_format, or the response contains no JSON at all (for
// example a reasoning model that returned only prose or an empty message), it
// retries once with a non-streaming corrective exchange that shows the model
// its unusable answer and asks for a bare JSON array.
func streamActionsContent(ctx context.Context, client llm.Client, req *llm.ChatCompletionRequest, messages []llm.Message, addTokensAndSendUpdate func(int)) (string, error) {
	content, streamErr := withTransientRetry(ctx, "actions", func() (string, error) {
		return streamCompletionContent(ctx, client, req)
	})
	if streamErr == nil && scanJSONValue(content) != "" {
		return content, nil
	}
	if streamErr != nil {
		if ctx.Err() != nil {
			return "", streamErr
		}
		// Retry any request failure once with a maximally compatible request:
		// no response_format/schema, no presence penalty and thinking disabled.
		// This covers providers and models that reject structured output or
		// optional parameters without failing the whole task.
		log.Printf("LLM action stream failed (%v); retrying with a compatibility request", streamErr)
	} else {
		log.Printf("LLM returned an empty or non-JSON action response; retrying non-streaming")
	}

	retryMessages := make([]llm.Message, len(messages))
	copy(retryMessages, messages)
	if len(retryMessages) > 0 && retryMessages[0].Role == llm.RoleSystem {
		retryMessages[0].Content += " Return only the JSON array of actions, with no reasoning, markdown, or extra text."
	}
	// Show the model its unusable answer and ask for a correction. This is
	// more reliable than a plain re-ask when the model returned an empty code
	// fence or prose instead of JSON.
	previous := strings.TrimSpace(content)
	switch {
	case previous != "":
		previous = truncateForLog(previous, 200)
	case streamErr != nil:
		previous = "(request failed)"
	default:
		previous = "(empty response)"
	}
	retryMessages = append(retryMessages,
		llm.Message{Role: llm.RoleAssistant, Content: previous},
		llm.Message{Role: llm.RoleUser, Content: `Your previous response contained no valid JSON actions. Respond again with ONLY a valid JSON array of actions, for example [{"i":1,"a":"st"}]. Do not use markdown code fences, comments, or any extra text.`},
	)
	addTokensAndSendUpdate(client.EstimateTokensFromMessages(retryMessages).EstimatedTokens)

	maxTokens := req.MaxTokens
	if maxTokens <= 0 || maxTokens > 4096 {
		// Keep the compatibility retry within the limit of models that only
		// support 4k completion tokens; action responses are small.
		maxTokens = 4096
	}
	resp, err := withTransientRetry(ctx, "actions (compatibility request)", func() (*llm.ChatCompletionResponse, error) {
		return client.CreateChatCompletion(ctx, &llm.ChatCompletionRequest{
			Model:         req.Model,
			Temperature:   0, // omit: some reasoning models reject non-default temperature
			MaxTokens:     maxTokens,
			Messages:      retryMessages,
			Stream:        false,
			JSONMode:      false,
			ThinkingLevel: "",
		})
	})
	if err != nil {
		if streamErr != nil {
			return "", fmt.Errorf("action request for model %q failed (%v); compatibility retry failed (%w)", req.Model, streamErr, err)
		}
		return "", err
	}
	if len(resp.Choices) == 0 {
		if streamErr != nil {
			return "", streamErr
		}
		return "", errors.New("LLM returned no choices")
	}
	retryContent := resp.Choices[0].Message.Content
	log.Printf("Action retry response: %s", truncateForLog(retryContent, 200))
	return retryContent, nil
}

// streamCompletionContent streams a chat completion and returns the assembled
// text content.
func streamCompletionContent(ctx context.Context, client llm.Client, req *llm.ChatCompletionRequest) (string, error) {
	stream, err := client.CreateChatCompletionStream(ctx, req)
	if err != nil {
		return "", err
	}
	if stream == nil {
		return "", errors.New("stream is nil")
	}
	defer func() {
		if closeErr := stream.Close(); closeErr != nil {
			log.Printf("Error closing stream: %v", closeErr)
		}
	}()

	fmt.Print("\nStreaming response: ")

	var content strings.Builder
	for {
		select {
		case <-ctx.Done():
			log.Printf("LLM stream canceled for task")
			return "", ctx.Err()
		default:
		}

		response, err := stream.Recv()
		if err != nil {
			if err == io.EOF {
				// Some providers put the last content chunk and the
				// finish_reason in the same message; keep that content.
				if response != nil && len(response.Choices) > 0 {
					content.WriteString(response.Choices[0].Delta.Content)
					if response.Choices[0].Delta.Content != "" {
						fmt.Print(response.Choices[0].Delta.Content)
					}
				}
				fmt.Println("\n=== STREAM COMPLETED ===")
				return content.String(), nil
			}
			return "", err
		}
		if response == nil {
			return content.String(), nil
		}
		if len(response.Choices) > 0 {
			content.WriteString(response.Choices[0].Delta.Content)
			if response.Choices[0].Delta.Content != "" {
				fmt.Print(response.Choices[0].Delta.Content)
			}
		}
	}
}

// unwrapActionArray accepts responses where the model wrapped the action array
// in an object (common with JSON object mode) and returns the array JSON.
func unwrapActionArray(content string) string {
	s := strings.TrimSpace(content)
	if !strings.HasPrefix(s, "{") {
		return content
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(s), &obj); err != nil {
		return content
	}
	for _, key := range []string{"actions", "action", "results", "result", "data", "output"} {
		raw, ok := obj[key]
		if !ok {
			continue
		}
		value := strings.TrimSpace(string(raw))
		if strings.HasPrefix(value, "[") {
			return value
		}
		if strings.HasPrefix(value, "{") {
			return "[" + value + "]"
		}
	}
	return content
}

// parseActionsJSON parses an action array from a raw array, a wrapped object,
// or JSON embedded in markdown/prose.
func parseActionsJSON(content string) ([]actionpkg.Action, error) {
	if strings.TrimSpace(content) == "" {
		return nil, errors.New("LLM returned an empty response")
	}

	normalized := unwrapActionArray(content)
	var actions []actionpkg.Action
	if err := json.Unmarshal([]byte(normalized), &actions); err == nil {
		if len(actions) == 0 {
			return nil, nil
		}
		if filtered := dropInvalidActions(actions); len(filtered) > 0 {
			return filtered, nil
		}
	}

	for _, jsonString := range extractJSONFromMarkdown(normalized) {
		jsonString = unwrapActionArray(jsonString)
		var actionArray []actionpkg.Action
		if err := json.Unmarshal([]byte(jsonString), &actionArray); err == nil {
			actions = append(actions, actionArray...)
			log.Println("Successfully parsed action array with", len(actionArray), "actions")
			continue
		}
		var singleAction actionpkg.Action
		if err := json.Unmarshal([]byte(jsonString), &singleAction); err == nil {
			actions = append(actions, singleAction)
			log.Println("Successfully parsed single action:", actionpkg.FormatVerbose(singleAction))
		}
	}

	if len(actions) == 0 {
		return nil, fmt.Errorf("failed to parse any valid actions from LLM response: %s", truncateForLog(content, 200))
	}
	filtered := dropInvalidActions(actions)
	if len(filtered) == 0 {
		return nil, fmt.Errorf("failed to parse any valid actions from LLM response: %s", truncateForLog(content, 200))
	}
	return filtered, nil
}

// dropInvalidActions removes entries that carry no action code, which can
// appear when a model returns an object that matches no known action shape.
func dropInvalidActions(actions []actionpkg.Action) []actionpkg.Action {
	result := make([]actionpkg.Action, 0, len(actions))
	for _, a := range actions {
		if strings.TrimSpace(a.Code) == "" {
			continue
		}
		result = append(result, a)
	}
	return result
}

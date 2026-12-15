package llm

import (
	"encoding/json"
	"strings"

	"github.com/openai/openai-go"
	"github.com/openai/openai-go/shared"
)

// responseFormatSupport describes which native JSON output modes a provider's
// endpoint supports.
type responseFormatSupport struct {
	JSONObject bool
	JSONSchema bool
}

// openAIResponseFormat builds the response_format parameter for an
// OpenAI-compatible endpoint.
//
// A strict JSON schema is preferred when the caller provides one because it
// constrains both syntax and shape. JSON object mode is the fallback: it only
// guarantees valid JSON syntax, but that is still far more reliable than
// parsing JSON out of free-form model output. Providers with no support send
// nothing and rely on prompt instructions plus the tolerant JSON parsers.
func openAIResponseFormat(req *ChatCompletionRequest, support responseFormatSupport) openai.ChatCompletionNewParamsResponseFormatUnion {
	if support.JSONSchema && len(req.JSONSchema) > 0 {
		var schema map[string]any
		if err := json.Unmarshal(req.JSONSchema, &schema); err == nil {
			return openai.ChatCompletionNewParamsResponseFormatUnion{
				OfJSONSchema: &shared.ResponseFormatJSONSchemaParam{
					JSONSchema: shared.ResponseFormatJSONSchemaJSONSchemaParam{
						Name:   "response",
						Strict: openai.Bool(true),
						Schema: schema,
					},
				},
			}
		}
	}
	if support.JSONObject && req.JSONMode {
		object := shared.NewResponseFormatJSONObjectParam()
		return openai.ChatCompletionNewParamsResponseFormatUnion{OfJSONObject: &object}
	}
	return openai.ChatCompletionNewParamsResponseFormatUnion{}
}

// IsResponseFormatUnsupportedError reports whether err indicates that the
// endpoint rejected the response_format parameter (for example an older model
// or a proxy that does not implement structured output).
func IsResponseFormatUnsupportedError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "response_format") ||
		strings.Contains(msg, "response format") ||
		strings.Contains(msg, "json_schema") ||
		strings.Contains(msg, "json schema") ||
		strings.Contains(msg, "json_object") ||
		strings.Contains(msg, "json object") ||
		strings.Contains(msg, "structured output")
}

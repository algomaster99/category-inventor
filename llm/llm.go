package llm

import (
	"context"
	"encoding/json"

	"github.com/pkg/errors"
	"google.golang.org/genai"
)

var GeminiFlash = "gemini-2.5-flash"

func GenerateTextContent(ctx context.Context, client *genai.Client, model string, config *genai.GenerateContentConfig, prompt ...*genai.Part) (string, error) {
	contents := []*genai.Content{{Parts: prompt, Role: "user"}}
	resp, err := client.Models.GenerateContent(ctx, model, contents, config)
	if err != nil {
		return "", errors.Wrap(err, "failed to generate content")
	}
	if len(resp.Candidates) == 0 {
		return "", errors.New("no candidates returned")
	}
	candidate := resp.Candidates[0]
	if candidate.FinishReason != genai.FinishReasonStop {
		return "", errors.Errorf("generating content: %s", candidate.FinishMessage)
	}
	switch len(candidate.Content.Parts) {
	case 0:
		return "", errors.New("empty response content")
	case 1:
		if candidate.Content.Parts[0].Text != "" {
			return candidate.Content.Parts[0].Text, nil
		}
		return "", errors.New("part is not text")
	default:
		return "", errors.New("multiple response parts")
	}
}

func GenerateTypedContent(ctx context.Context, client *genai.Client, model string, config *genai.GenerateContentConfig, out any, prompt ...*genai.Part) error {
	if config == nil || config.ResponseSchema == nil {
		return errors.New("generate config must set a schema")
	}
	if config.ResponseMIMEType != "application/json" {
		return errors.New("generate config must set a JSON MIME type")
	}
	text, err := GenerateTextContent(ctx, client, model, config, prompt...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return errors.Wrap(err, "parsing JSON response")
	}
	return nil
}

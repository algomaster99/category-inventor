package logs

import "google.golang.org/genai"

type SummarizedLog struct {
	Name     string `json:"name"`
	Content  string `json:"content"`
	Summary  string `json:"summary"`
	Category string `json:"category"`
	Exists   bool   `json:"exists"`
}

var LogSchema = &genai.Schema{
	Type: genai.TypeObject,
	Properties: map[string]*genai.Schema{
		"summary":  {Type: genai.TypeString, Description: "A one line summary of the log content."},
		"category": {Type: genai.TypeString, Description: "The name of the category that best fits the log content. If none of the existing categories fit, create a new category name."},
		"exists":   {Type: genai.TypeBoolean, Description: "true if the category already exists, false otherwise."},
	},
	Required: []string{"summary", "category", "exists"},
}

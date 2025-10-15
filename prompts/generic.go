package prompts

import (
	"google.golang.org/genai"
)

var BasePrompt = &genai.Part{
	Text: `You are an expert in coming up with assigning and creating new categories for logs.
You will be provided with a set of preexisting categories with examples and a set of logs.
Your task is to analyze the logs and summarize them based on one of the existing categories or create a new category if none of the existing ones fit well.
When creating a new category, ensure it is distinct and does not overlap with existing categories.
Provide a clear and concise name for the new category.
Your response should be a JSON object with three fields: summary, category, alreadyExists.
- summary: A one line summary of the log content.
- category: The name of the category that best fits the log content. If none of the existing categories fit, create a new category name.
- exists: true if the category already exists, false otherwise.`,
}

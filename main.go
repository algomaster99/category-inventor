package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/algomaster99/category-inventor/llm"
	"github.com/algomaster99/category-inventor/logs"
	"github.com/algomaster99/category-inventor/prompts"

	"github.com/google/oss-rebuild/tools/ctl/pipe"
	"github.com/pkg/errors"
	"google.golang.org/genai"
)

var (
	project = flag.String("project", "", "The GCP project to use.")
	mode    = flag.String("mode", "build", "The mode to run the program for (e.g., build or stabilize).")
)

// config holds the application's configuration and shared resources.
type config struct {
	aiClient          *genai.Client
	ctx               context.Context
	typedContentCfg   *genai.GenerateContentConfig
	textContentCfg    *genai.GenerateContentConfig
	logProcessingMode string
}

func main() {
	// The main function now orchestrates the workflow and handles fatal errors.
	if err := run(); err != nil {
		log.Fatalf("An error occurred: %v", err)
	}
	log.Println("Processing complete.")
}

// run contains the main application logic.
func run() error {
	flag.Parse()
	filePaths := flag.Args()

	cfg, err := setup(filePaths)
	if err != nil {
		return errors.Wrap(err, "application setup failed")
	}

	// Step 1: Perform initial categorization of logs.
	log.Println("Step 1: Starting initial log categorization...")
	summarizedLogs, err := categorizeLogs(cfg, filePaths)
	if err != nil {
		return errors.Wrap(err, "failed to categorize logs")
	}
	log.Printf("Step 1: Completed. Categorized %d logs.", len(summarizedLogs))

	// Step 2: Generate a summary from all categories.
	log.Println("Step 2: Generating summary...")
	summary, err := generateSummary(cfg, summarizedLogs)
	if err != nil {
		return errors.Wrap(err, "failed to generate summary")
	}
	log.Println("Step 2: Summary generated.")

	// Step 3: Consolidate the category for each log based on the summary.
	log.Println("Step 3: Consolidating categories...")
	if err := consolidateCategories(cfg, summarizedLogs, summary); err != nil {
		return errors.Wrap(err, "failed to consolidate categories")
	}
	log.Println("Step 3: Categories consolidated.")

	return nil
}

// setup validates inputs and initializes the application configuration.
func setup(filePaths []string) (*config, error) {
	if *project == "" {
		return nil, errors.New("GCP project must be specified with --project flag")
	}
	if len(filePaths) == 0 {
		return nil, errors.New("no log files provided. Usage: go run main.go [flags] <file1> <file2> ...")
	}

	log.Printf("Found %d log files to process.", len(filePaths))
	ctx := context.Background()

	aiClient, err := genai.NewClient(ctx, &genai.ClientConfig{
		Backend:  genai.BackendVertexAI,
		Project:  *project,
		Location: "us-central1",
	})
	if err != nil {
		return nil, errors.Wrap(err, "failed to create AI client")
	}

	return &config{
		aiClient:          aiClient,
		ctx:               ctx,
		logProcessingMode: *mode,
		typedContentCfg: &genai.GenerateContentConfig{
			Temperature:      genai.Ptr(float32(0.0)),
			MaxOutputTokens:  int32(8192),
			ResponseMIMEType: "application/json",
			ResponseSchema:   logs.LogSchema,
		},
		textContentCfg: &genai.GenerateContentConfig{
			Temperature:     genai.Ptr(float32(0.0)),
			MaxOutputTokens: int32(8192),
		},
	}, nil
}

// categorizeLogs reads log files in parallel and performs an initial categorization.
func categorizeLogs(cfg *config, filePaths []string) ([]logs.SummarizedLog, error) {
	outputFile := "categorized_logs_1.txt"
	summaryFile, err := os.Create(outputFile)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to create summary file %s", outputFile)
	}
	defer summaryFile.Close()

	var summarizedLogs []logs.SummarizedLog
	categorizationPipe := pipe.ParInto(4, pipe.FromSlice(filePaths), func(filePath string, out chan<- logs.SummarizedLog) {
		logContent, err := readFile(filePath)
		if err != nil {
			log.Printf("ERROR reading file %s: %v", filePath, err)
			return // Skip file on read error
		}

		var summarizedLog logs.SummarizedLog
		parts := promptBuilder(logContent, cfg.logProcessingMode)
		if err := llm.GenerateTypedContent(cfg.ctx, cfg.aiClient, "gemini-2.5-flash", cfg.typedContentCfg, &summarizedLog, parts...); err != nil {
			log.Printf("ERROR generating category for %s: %v", filePath, err)
			return // Skip file on generation error
		}

		summarizedLog.Name = filePath
		summarizedLog.Content = logContent
		out <- summarizedLog
	})

	for sl := range categorizationPipe.Out() {
		summarizedLogs = append(summarizedLogs, sl)
		summaryText := fmt.Sprintf("File: %s\nCategory: %s\nSummary: %s\nExists: %t\n\n", sl.Name, sl.Category, sl.Summary, sl.Exists)
		if _, err := summaryFile.WriteString(summaryText); err != nil {
			log.Printf("Failed to write summary for %s to file: %v", sl.Name, err)
		}
	}

	return summarizedLogs, nil
}

// generateSummary creates a consolidated summary from the initial categories.
func generateSummary(cfg *config, summarizedLogs []logs.SummarizedLog) (string, error) {
	parts := []*genai.Part{{Text: "Based on the following categories and their summaries, please give a short summary with concrete bullet wise categories and make sure they don't overlap. Do mention which ones are new categories and which ones are existing categories."}}
	for _, sl := range summarizedLogs {
		parts = append(parts, &genai.Part{Text: fmt.Sprintf("Category: %s,Summary: %s", sl.Category, sl.Summary)})
	}

	summary, err := llm.GenerateTextContent(cfg.ctx, cfg.aiClient, "gemini-2.5-flash", cfg.textContentCfg, parts...)
	if err != nil {
		return "", errors.Wrap(err, "generating final summary text failed")
	}

	outputFile := "final_summary.txt"
	if err := os.WriteFile(outputFile, []byte(summary), 0644); err != nil {
		return "", errors.Wrapf(err, "failed to write final summary to %s", outputFile)
	}

	return summary, nil
}

// consolidateCategories re-categorizes each log based on the summary.
func consolidateCategories(cfg *config, summarizedLogs []logs.SummarizedLog, summary string) error {
	outputFileName := "categorized_logs_2.txt"
	file, err := os.Create(outputFileName)
	if err != nil {
		return errors.Wrapf(err, "failed to create output file %s", outputFileName)
	}
	defer file.Close()

	consolidationPipe := pipe.ParInto(4, pipe.FromSlice(summarizedLogs), func(sl logs.SummarizedLog, out chan<- string) {
		prompts := []*genai.Part{
			{Text: "Based on the following summary, please classify the log into one of the following categories as given in the summary. Keep it short and specific the category in bold and then reason in one line."},
			{Text: summary},
			{Text: "Error:"},
			{Text: sl.Summary},
		}

		consolidatedCategory, err := llm.GenerateTextContent(cfg.ctx, cfg.aiClient, "gemini-2.5-flash", cfg.textContentCfg, prompts...)
		if err != nil {
			log.Printf("ERROR generating consolidated category for %s: %v", sl.Name, err)
			return // Skip this file
		}
		out <- fmt.Sprintf("File: %s\nOriginal Category: %s\nConsolidated Category: %s\nExists: %t\n\n", sl.Name, sl.Category, consolidatedCategory, sl.Exists)
	})

	for result := range consolidationPipe.Out() {
		if _, err := file.WriteString(result); err != nil {
			log.Printf("Failed to write to output file: %v", err)
		}
	}

	log.Printf("Final analysis written to '%s'.", outputFileName)
	return nil
}

// promptBuilder constructs the initial categorization prompt based on the mode.
func promptBuilder(logContent, mode string) []*genai.Part {
	var parts []*genai.Part
	if mode == "build" {
		parts = append(parts,
			prompts.BasePrompt,
			prompts.Certificate,
			prompts.WrongToolchain,
			prompts.ArtifactNotFound,
			prompts.MavenSSL,
			prompts.BuildSuccess,
		)
	}
	return append(parts, &genai.Part{Text: logContent})
}

// readFile reads a file and truncates its content if it's too long.
func readFile(path string) (string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	const maxLen = 32000
	if len(content) > maxLen {
		content = content[len(content)-maxLen:]
	}
	return string(content), nil
}

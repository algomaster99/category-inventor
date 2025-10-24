package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sync"

	"github.com/pkg/errors"
	"google.golang.org/genai"
)

type Artifact struct {
	Path  string
	Mvnc  string
	Gaoss string
	Diff  string
}

type SummarizedRebuild struct {
	name    string
	summary string
}

// walkAndFindFiles walks a directory and returns a slice of file paths.
func findJavaPDiffs(dirPath string, out chan<- string) {
	err := filepath.Walk(dirPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && info.Name() == "from-gaoss.java" {
			out <- path
			return io.EOF // Stop the walk after finding one file
		}
		return nil
	})
	if err != nil && err != io.EOF {
		// Handle errors that are not io.EOF, which is a normal termination signal
		log.Println(err)
	}
}

func createArtifact(path string, out chan<- Artifact) {
	dir := filepath.Dir(path)
	gaossPath := filepath.Join(dir, "from-gaoss.java")
	mvncPath := filepath.Join(dir, "from-mvnc.java")
	contentGaoss, err := readFile(gaossPath)
	if err != nil {
		return
	}
	contentMvnc, err := readFile(mvncPath)
	if err != nil {
		return
	}
	diffPath := filepath.Join(dir, "diff.txt")
	// Check if diff.txt already exists
	if _, err := os.Stat(diffPath); err == nil {
		// diff.txt already exists, skip processing
		contentDiff, err := readFile(diffPath)
		if err != nil {
			return
		}
		out <- Artifact{Gaoss: firstN(contentGaoss, 30000), Mvnc: firstN(contentMvnc, 30000), Diff: string(contentDiff), Path: dir}
		return
	}
	cmd := []string{"diff", "-u", gaossPath, mvncPath}
	diffBytes, err := exec.Command(cmd[0], cmd[1:]...).CombinedOutput()
	if err != nil {
		// diff returns exit code 1 when files differ, so we ignore that error
		if exitErr, ok := err.(*exec.ExitError); !ok || exitErr.ExitCode() != 1 {
			log.Println("Error executing diff command:", err)
			return
		}
	}
	diffContent := string(diffBytes)
	err = os.WriteFile(diffPath, diffBytes, 0644)
	if err != nil {
		log.Println("Error writing diff file:", err)
		return
	}
	out <- Artifact{Gaoss: firstN(contentGaoss, 30000), Mvnc: firstN(contentMvnc, 30000), Diff: diffContent, Path: dir}
}

func readFile(path string) (string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(content), nil
}

func firstN(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func getTopLevelDirs(root string) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() {
			dirs = append(dirs, filepath.Join(root, entry.Name()))
		}
	}
	return dirs, nil
}

func main() {
	dirs, err := getTopLevelDirs("enter dir")
	if err != nil {
		log.Fatal(err)
	}
	p := ParInto(10, FromSlice(dirs), findJavaPDiffs)

	p2 := ParInto(10, p, createArtifact)

	config := &genai.GenerateContentConfig{
		Temperature:     genai.Ptr(float32(0.1)),
		MaxOutputTokens: int32(16000),
	}

	aiClient, _ := genai.NewClient(context.Background(), &genai.ClientConfig{
		Backend:  genai.BackendVertexAI,
		Project:  "enter cloud project",
		Location: "us-central1",
	})

	logFile, _ := os.Create("unqiue.log")
	log.Default().SetOutput(logFile)
	defer logFile.Close()

	p3 := ParInto(10, p2, func(in Artifact, out chan<- SummarizedRebuild) {
		promptText := ""
		promptText += "Gaoss:\n" + in.Gaoss + "\n\n"
		promptText += "Mvnc:\n" + in.Mvnc + "\n\n"
		promptText += "Diff:\n" + in.Diff + "\n\n"
		parts := []*genai.Part{
			{Text: "Please summarize the differences between the Gaoss and Mvnc source files provided to you. I have also computed the diff between them in Diff. Be precise about the differences in source code between them and don't give a high level response. I am Java expert. I can understand whatever jargon you will throw at me. Remember to keep it short one line."},
			{Text: promptText},
		}
		txt, err := GenerateTextContent(context.Background(), aiClient, "gemini-2.5-flash", config, parts...)
		if err != nil {
			log.Println(errors.Wrap(err, "sending message"))
			return
		}
		log.Printf("%s;%s", in.Path, txt)
		out <- SummarizedRebuild{name: in.Path, summary: txt}
	})

	var parts []*genai.Part
	var summaries []SummarizedRebuild
	for s := range p3.Out() {
		if s.summary == "" {
			continue
		}
		parts = append(parts, &genai.Part{Text: s.summary})
		summaries = append(summaries, s)
	}
	parts = append([]*genai.Part{{Text: "Based on the following error summaries, please give a short summary."}}, parts...)
	finalSummary, err := GenerateTextContent(context.Background(), aiClient, "gemini-2.5-flash", config, parts...)
	if err != nil {
		log.Println(errors.Wrap(err, "generating failure classes"))
		return
	}
	summaryFile := "final_summary.txt"
	err = os.WriteFile(summaryFile, []byte(finalSummary), 0644)
	if err != nil {
		log.Println(errors.Wrap(err, "writing summary file"))
		return
	}
	log.Println("Final summary written to:", summaryFile)

	p4 := ParInto(10, FromSlice(summaries), func(in SummarizedRebuild, out chan<- string) {
		var prompts []*genai.Part

		prompts = append(prompts, &genai.Part{Text: "Based on the following summary, please classify the error into one of the following categories as given in the summary. Keep it short and specific the category in bold and then reason in one line."})
		prompts = append(prompts, &genai.Part{Text: finalSummary})
		prompts = append(prompts, &genai.Part{Text: "Error:"})
		prompts = append(prompts, &genai.Part{Text: in.summary})

		category, err := GenerateTextContent(context.Background(), aiClient, "gemini-2.5-flash", config, prompts...)
		if err != nil {
			log.Println(errors.Wrap(err, "generating error category"))
			return
		}
		out <- fmt.Sprintf("Name: %s\nCategory: %s\n\n", in.name, category)
	})

	categoriesLogFile, _ := os.Create("categories.log")
	log.Default().SetOutput(categoriesLogFile)
	defer categoriesLogFile.Close()
	for s := range p4.Out() {
		log.Println(s)
	}

}

// Matt's library

type Pipe[T any] struct {
	Width int
	steps []<-chan T
}

// From creates a Pipe from the given input channel.
func From[T any](in <-chan T) Pipe[T] {
	return Pipe[T]{steps: []<-chan T{in}, Width: cap(in)}
}

// FromSlice creates a Pipe from the given input slice.
func FromSlice[T any](in []T) Pipe[T] {
	out := make(chan T)
	go func() {
		for _, t := range in {
			out <- t
		}
		close(out)
	}()
	return From(out)
}

// DoFor adds a pipeline combinator.
// NOTE: fn is responsible for closing "in".
func (p Pipe[T]) DoFor(fn func(in <-chan T, out chan<- T)) Pipe[T] {
	next := make(chan T, p.Width)
	go fn(p.steps[len(p.steps)-1], next)
	p.steps = append(p.steps, next)
	return p
}

// Do adds a per-item combinator.
func (p Pipe[T]) Do(fn func(in T, out chan<- T)) Pipe[T] {
	return p.DoFor(do(fn))
}

// ParDo adds an out-of-order, concurrent pipeline combinator.
func (p Pipe[T]) ParDo(concurrency int, fn func(in T, out chan<- T)) Pipe[T] {
	return p.DoFor(parDo(concurrency, fn))
}

// Out produces the final output channel.
func (p Pipe[T]) Out() <-chan T {
	return p.steps[len(p.steps)-1]
}

// IntoFor takes the input pipe and transforms it to another type.
func IntoFor[T, S any](in Pipe[T], fn func(in <-chan T, out chan<- S)) Pipe[S] {
	next := make(chan S, in.Width)
	go fn(in.steps[len(in.steps)-1], next)
	out := From(next)
	return out
}

// Into takes the input pipe and transforms it to another type.
func Into[T, S any](in Pipe[T], fn func(in T, out chan<- S)) Pipe[S] {
	return IntoFor(in, do(fn))
}

// ParInto takes the input pipe and transforms it to another type in parallel.
func ParInto[T, S any](concurrency int, in Pipe[T], fn func(in T, out chan<- S)) Pipe[S] {
	return IntoFor(in, parDo(concurrency, fn))
}

func do[T, S any](fn func(in T, out chan<- S)) func(in <-chan T, out chan<- S) {
	return func(in <-chan T, out chan<- S) {
		defer close(out)
		for t := range in {
			fn(t, out)
		}
	}
}

func parDo[T, S any](concurrency int, fn func(in T, out chan<- S)) func(in <-chan T, out chan<- S) {
	return func(in <-chan T, out chan<- S) {
		defer close(out)
		if concurrency < 0 {
			concurrency = math.MaxInt
		}
		bucket := make(chan struct{}, concurrency)
		var wg sync.WaitGroup
		for t := range in {
			wg.Add(1)
			bucket <- struct{}{}
			go func() {
				defer wg.Done()
				fn(t, out)
				<-bucket
			}()
		}
		wg.Wait()
	}
}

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

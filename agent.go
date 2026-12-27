package main

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

//go:embed prompt.txt
var systemPrompt string

//go:embed schema.json
var answerSchema string

// ompSettings are laid over the player's own omp settings for our runs.
//
//go:embed omp.yml
var ompSettings []byte

const agentTimeout = 150 * time.Second

// reply is what the ai returns (schema.json).
type reply struct {
	Summary    string       `json:"summary"`
	Steps      []string     `json:"steps"`
	Places     []place      `json:"places"`
	Items      []neededItem `json:"items"`
	Sources    []string     `json:"sources"`
	Confidence string       `json:"confidence"`

	searched bool // whether it looked anything up on the web
}

type place struct {
	Name string   `json:"name"`
	Zone string   `json:"zone"`
	X    *float64 `json:"x"`
	Y    *float64 `json:"y"`
	Note string   `json:"note"`
}

type neededItem struct {
	Name  string `json:"name"`
	Count *int   `json:"count"`
}

// askOmp runs omp with web search and nothing else: no files, no commands, none of
// the player's extensions, skills, rules or memory. stage is called as it moves on.
func askOmp(model, prompt string, stage func(string)) (*reply, error) {
	bin, err := exec.LookPath("omp")
	if err != nil {
		return nil, errors.New("omp isn't installed, or isn't on the path the helper app sees.")
	}
	// An empty folder to run in, so nothing nearby ends up in the prompt.
	dir, err := os.MkdirTemp("", "askai")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	settings, schema := filepath.Join(dir, "omp.yml"), filepath.Join(dir, "schema.json")
	if err := errors.Join(os.WriteFile(settings, ompSettings, 0o600), os.WriteFile(schema, []byte(answerSchema), 0o600)); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), agentTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-p", "--mode", "json",
		"--no-tools", "--tools", "web_search",
		"--no-session", "--no-title", "--no-skills", "--no-rules", "--no-context-files", "--no-judge",
		"--config", settings, "--model", model,
		"--system-prompt", systemPrompt, "--output-schema", schema)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(prompt)
	cmd.WaitDelay = 2 * time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	answer, failure := readStream(bufio.NewReader(stdout), stage)
	timedOut := ctx.Err() != nil
	if answer != nil {
		cancel() // it has nothing left to say
	}
	err = cmd.Wait()
	switch {
	case answer != nil:
		return answer, nil
	case timedOut:
		return nil, errors.New("the ai took too long to answer.")
	case failure != "":
		return nil, errors.New("the ai said: " + failure)
	case err != nil:
		return nil, fmt.Errorf("omp stopped (%v): %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil, errors.New("omp finished without an answer.")
}

// readStream follows omp's event stream to its answer, or to the last thing that went
// wrong when there is none.
func readStream(r *bufio.Reader, stage func(string)) (answer *reply, failure string) {
	searched := false
	for {
		line, err := r.ReadBytes('\n')
		var event struct {
			Type     string
			ToolName string
			IsError  bool
			Args     struct{ Query string }
			Message  json.RawMessage
			Result   json.RawMessage
		}
		if json.Unmarshal(line, &event) == nil {
			switch event.Type {
			case "tool_execution_start":
				switch event.ToolName {
				case "web_search":
					searched = true
					stage("searching: " + event.Args.Query)
				case "yield":
					stage("writing it up")
				}
			case "tool_execution_end":
				var result struct {
					Details struct {
						Status string
						Data   *reply
					}
				}
				if event.ToolName == "yield" && !event.IsError && json.Unmarshal(event.Result, &result) == nil &&
					result.Details.Status == "success" && result.Details.Data != nil {
					result.Details.Data.searched = searched
					return result.Details.Data, ""
				}
			case "message_end":
				var message struct{ ErrorMessage string }
				if json.Unmarshal(event.Message, &message) == nil && message.ErrorMessage != "" {
					failure = message.ErrorMessage
				}
			}
		}
		if err != nil {
			return nil, failure
		}
	}
}

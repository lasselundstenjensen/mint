package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/rs/zerolog"

	"github.com/lasselundstenjensen/mint/internal/config"
	"github.com/lasselundstenjensen/mint/internal/core"
	"github.com/lasselundstenjensen/mint/internal/runner"
	"github.com/lasselundstenjensen/mint/schema"
)

// agentSetup is how an agent is configured.
type agentSetup struct {
	config.Agent
	prompt string // the content of its prompt file
}

// hash tells this setup from any other (R-AGT-03).
func (a agentSetup) hash() (string, error) {
	data, err := json.Marshal(a.Agent)
	return fmt.Sprintf("%x", sha256.Sum256(append(data, a.prompt...))), err
}

// agentWithRole is the first agent with this role in agents.yaml at the tip
// of branch. A PR is worked on by the agents of the branch it targets, so
// it cannot change the agent that reviews it (ADR 0012).
func (s *Service) agentWithRole(ctx context.Context, branch, role string) (agentSetup, error) {
	agents, prompts, err := config.ParseAgents(func(name string) ([]byte, error) {
		data, err := s.repo.ReadFile(ctx, branch, config.Dir+"/"+name)
		if errors.Is(err, core.ErrNotFound) {
			return nil, nil
		}
		return data, err
	})
	if err != nil {
		return agentSetup{}, err
	}
	for _, a := range agents.Agents {
		if a.Role == role {
			return agentSetup{a, string(prompts[a.Prompt])}, nil
		}
	}
	return agentSetup{}, fmt.Errorf("%s/%s on %s lists no %s: add one", config.Dir, config.AgentsFile, branch, role)
}

// startAgent returns the context for one run of an agent on an issue. What
// the agent does with it is signed with the run.
func (s *Service) startAgent(ctx context.Context, a agentSetup, issue string) (context.Context, error) {
	id, err := core.NewID(s.now())
	if err != nil {
		return nil, err
	}
	hash, err := a.hash()
	if err != nil {
		return nil, err
	}
	person, err := s.actor(ctx, "")
	if err != nil {
		return nil, err
	}
	return withAgentRun(ctx, core.AgentRun{ID: id, Version: a.Version, Model: a.Model, Config: hash, Issue: issue, StartedBy: person}), nil
}

// ClaudeCode are the agents of .mint/agents.yaml, run with Claude Code
// (ADR 0012). command is how to start it, normally "claude".
func (s *Service) ClaudeCode(command string) Agents {
	return claudeCode{s, runner.ClaudeCode{Command: command}}
}

// ClaudeCodeReading are the same agents, kept from reading the user's files.
func (s *Service) ClaudeCodeReading(command string, reads runner.Reads) Agents {
	return claudeCode{s, runner.ClaudeCode{Command: command, Reads: &reads}}
}

// The tools of agents that only read the code, and of those that change it.
var (
	reading = []string{"Read", "Glob", "Grep"}
	writing = []string{"Read", "Glob", "Grep", "Edit", "Write", "Bash"}
)

type claudeCode struct {
	svc    *Service
	runner runner.ClaudeCode
}

// Author gives the agent the issue as text, and lets it change the code and
// run commands in its own copy.
func (c claudeCode) Author(ctx context.Context, task AgentTask) (Authored, error) {
	answer, err := c.run(ctx, task, authorInput(task.Issue), "author", writing...)
	if err != nil {
		return Authored{}, err
	}
	return authorFrom(answer)
}

// Fix gives the agent the PR, its reviews and its diff as text, and lets it
// change the code and run commands in its own copy.
func (c claudeCode) Fix(ctx context.Context, task AgentTask) (Fixed, error) {
	diff, err := c.svc.Diff(ctx, task.PR.ID, task.PR.Revision)
	if err != nil {
		return Fixed{}, err
	}
	open := openComments(task.PR)
	input := fixerInput(task.Issue, task.PR, open, diff)
	if task.Conflict != "" {
		open = nil // it answers the conflict, not the comments
		input = conflictInput(task.Issue, task.PR, task.Conflict, diff)
	}
	answer, err := c.run(ctx, task, input, "fixer", writing...)
	if err != nil {
		return Fixed{}, err
	}
	texts, question, err := fixerAnswer(answer, open)
	if err != nil {
		return Fixed{}, err
	}
	fixed := Fixed{Question: question}
	for i, text := range texts {
		fixed.Replies = append(fixed.Replies, ThreadInput{Review: open[i].review, Comment: open[i].Number, Body: text})
	}
	return fixed, nil
}

// Review gives the agent the issue, the PR and its diff as text, and lets it
// read the code but not change it.
func (c claudeCode) Review(ctx context.Context, task AgentTask) (ReviewInput, error) {
	diff, err := c.svc.Diff(ctx, task.PR.ID, task.PR.Revision)
	if err != nil {
		return ReviewInput{}, err
	}
	policy, err := c.svc.policyAt(ctx, task.PR.TargetBranch)
	if err != nil {
		return ReviewInput{}, err
	}
	answer, err := c.run(ctx, task, reviewerInput(task.Issue, task.PR, diff), "reviewer", reading...)
	if err != nil {
		return ReviewInput{}, err
	}
	in, err := reviewFrom(answer, task.PR.CriticalAreas, policy.ConfidenceThreshold)
	if err != nil {
		return in, err
	}
	line := zerolog.Ctx(ctx).Info().Str("verdict", in.Verdict).Int("comments", len(in.Comments))
	if in.Escalation != nil {
		line = line.Str("trigger", in.Escalation.Trigger).Str("rule", in.Escalation.Rule)
	}
	line.Msg("verdict derived from the agent's answer")
	return in, nil
}

// runLog is the log of one run of an agent: all that went in and came out
// (R-AGT-11).
type runLog struct {
	core.AgentRun
	Agent   config.Agent    `json:"agent"`
	Prompt  string          `json:"prompt"`
	Dir     string          `json:"dir"`
	Input   string          `json:"input"`
	PR      string          `json:"pr,omitempty"`
	Started time.Time       `json:"started"`
	Ended   time.Time       `json:"ended"`
	CLI     string          `json:"cli"`    // version of Claude Code
	Output  string          `json:"output"` // a transcript: all the agent said and did
	Answer  json.RawMessage `json:"answer,omitempty"`
	Error   string          `json:"error,omitempty"`
}

// run runs the agent on input and returns its answer, which follows the
// named schema. It logs the run also when that fails or is stopped.
func (c claudeCode) run(ctx context.Context, task AgentTask, input, answer string, tools ...string) (json.RawMessage, error) {
	form, err := schema.FS.ReadFile(answer + ".schema.json")
	if err != nil {
		return nil, err
	}
	a := task.setup
	log := runLog{AgentRun: *agentRun(ctx), Agent: a.Agent, Prompt: a.prompt, Dir: task.Dir, Input: input, Started: c.svc.now()}
	if task.PR != nil {
		log.PR = task.PR.ID
	}
	zlog := zerolog.Ctx(ctx).With().Str("agent", a.Name).Logger()
	zlog.Info().Str("role", a.Role).Str("version", a.Version).Str("model", a.Model).Int("max_minutes", a.MaxMinutes).
		Str("dir", task.Dir).Int("input_bytes", len(input)).Msg("agent started")
	res, failed := c.runner.Run(ctx, runner.Task{Dir: task.Dir, Role: a.prompt, Input: input, Model: a.Model, Tools: tools, Schema: string(form),
		MaxTime: time.Duration(a.MaxMinutes) * time.Minute})
	log.Ended, log.CLI, log.Output, log.Answer = c.svc.now(), res.Version, res.Output, res.Answer
	// mint writes the answer into PRs, reviews and comments (R-AGT-10).
	if kind := core.FindSecret(string(res.Answer)); failed == nil && kind != "" {
		failed = fmt.Errorf("the agent's answer holds %s", kind)
	}
	if failed != nil {
		log.Error = failed.Error()
	}
	zlog.Info().Err(failed).Dur("duration", log.Ended.Sub(log.Started)).Str("cli", res.Version).Int("answer_bytes", len(res.Answer)).Msg("agent ended")
	return res.Answer, errors.Join(failed, c.svc.logRun(context.WithoutCancel(ctx), log))
}

func (s *Service) logRun(ctx context.Context, log runLog) error {
	logger, ok := s.store.(core.RunLogger)
	if !ok {
		return errors.New("this backend cannot keep the log of an agent's run")
	}
	data, err := json.MarshalIndent(log, "", "  ")
	if err != nil {
		return err
	}
	return logger.LogRun(ctx, log.ID, data)
}

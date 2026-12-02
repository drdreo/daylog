// Package config defines typed machine-local settings, never a routing bypass.
package config

import (
	"encoding/json"
	"fmt"
	"github.com/drdreo/daylog/internal/durable"
	"github.com/drdreo/daylog/internal/store"
	"os"
	"path/filepath"
)

const Version = 2

type Scope struct {
	Harness   string   `json:"harness"`
	Directory string   `json:"directory"`
	Projects  []string `json:"projects"`
}
type Runner struct {
	Arguments      []string `json:"arguments"`
	CredentialType string   `json:"credential_type,omitempty"` // Legacy config field; Pi now resolves authentication itself.
	Binary         string   `json:"binary"`
	Path           string   `json:"path"`
	AgentDir       string   `json:"agent_dir"`
	Provider       string   `json:"provider"`
	Model          string   `json:"model"`
	TimeoutSeconds int      `json:"timeout_seconds"`
	MaxInputBytes  int      `json:"max_input_bytes"`
	MaxOutputBytes int      `json:"max_output_bytes"`
	CallsPerRun    int      `json:"calls_per_run"`
	CallsPerDay    int      `json:"calls_per_day"`
	MaxAttempts    int      `json:"max_attempts"`
}
type Config struct {
	Version               int      `json:"version"`
	Mode                  string   `json:"mode"`
	GHOwners              string   `json:"github_owners"`
	GHPollSeconds         int      `json:"github_poll_seconds"` // 0 disables scheduled polling
	Runner                Runner   `json:"runner"`
	QuietSeconds          int      `json:"quiet_seconds"`
	MaxWaitSeconds        int      `json:"max_wait_seconds"`
	BatchSize             int      `json:"batch_size"`
	EvidenceRetentionDays int      `json:"evidence_retention_days"`
	CloudProjects         []string `json:"cloud_projects,omitempty"` // Deprecated: accepted on read, ignored and cleared on load.
	CaptureScopes         []Scope  `json:"capture_scopes"`
}

func Defaults() Config {
	return Config{Version: Version, Mode: "live", GHPollSeconds: 300, Runner: Runner{Provider: "openai-codex", Model: "gpt-6.2-astra", TimeoutSeconds: 120, MaxInputBytes: 65536, MaxOutputBytes: 1048576, CallsPerRun: 2, CallsPerDay: 40, MaxAttempts: 3}, QuietSeconds: 60, MaxWaitSeconds: 300, BatchSize: 8, EvidenceRetentionDays: 14, CaptureScopes: []Scope{}}
}
func Path() (string, error) { r, e := store.DataDir(); return filepath.Join(r, "config.json"), e }
func Load() (Config, error) {
	if err := store.Ensure(); err != nil {
		return Config{}, err
	}
	p, e := Path()
	if e != nil {
		return Config{}, e
	}
	c := Defaults()
	c.Version = 0
	if err := durable.Read(p, &c); err != nil {
		if os.IsNotExist(err) {
			return Defaults(), nil
		}
		return Config{}, err
	}
	// Old per-project submission approval is no longer a curation gate.
	c.CloudProjects = nil
	return c, c.Validate()
}
func Save(c Config) error {
	c.CloudProjects = nil
	if err := c.Validate(); err != nil {
		return err
	}
	if err := store.Ensure(); err != nil {
		return err
	}
	p, _ := Path()
	unlock, err := durable.Lock(p+".lock", true)
	if err != nil {
		return err
	}
	defer unlock()
	return durable.JSON(p, c)
}

// SelectModel preserves even legacy or omitted settings, and checks the catalog
// under the same lock as config writers so the provider cannot change mid-check.
func SelectModel(model string, check func(Runner) error) error {
	p, err := Path()
	if err != nil {
		return err
	}
	unlock, err := durable.Lock(p+".lock", false)
	if err != nil {
		return err
	}
	defer unlock()
	c, err := Load()
	if err != nil {
		return err
	}
	if c.Runner.Binary == "" {
		return fmt.Errorf("no configured Pi executable")
	}
	var fields, runner map[string]json.RawMessage
	if err := durable.Read(p, &fields); err != nil {
		return err
	}
	if err := json.Unmarshal(fields["runner"], &runner); err != nil {
		return err
	}
	if err := check(c.Runner); err != nil {
		return err
	}
	runner["model"], err = json.Marshal(model)
	if err != nil {
		return err
	}
	fields["runner"], err = json.Marshal(runner)
	if err != nil {
		return err
	}
	return durable.JSON(p, fields)
}
func (c Config) Validate() error {
	if c.Version != Version {
		return fmt.Errorf("unsupported config version %d", c.Version)
	}
	// Accept old shadow configs without silently enabling their publication.
	// New installs are live; preview is now a per-invocation CLI flag.
	if c.Mode != "shadow" && c.Mode != "live" {
		return fmt.Errorf("mode must be shadow or live")
	}
	if c.GHPollSeconds != 0 && (c.GHPollSeconds < 60 || c.GHPollSeconds > 86400) {
		return fmt.Errorf("github_poll_seconds must be 0 (disabled) or 60..86400")
	}
	r := c.Runner
	if len(r.Arguments) > 16 {
		return fmt.Errorf("runner.arguments exceeds limit")
	}
	for _, arg := range r.Arguments {
		if len(arg) > 4096 {
			return fmt.Errorf("runner argument exceeds limit")
		}
	}
	if r.Provider == "" || r.Model == "" || r.TimeoutSeconds < 1 || r.TimeoutSeconds > 600 || r.MaxInputBytes < 1024 || r.MaxInputBytes > 262144 || r.MaxOutputBytes < 1024 || r.MaxOutputBytes > 4194304 || r.CallsPerRun < 1 || r.CallsPerRun > 20 || r.CallsPerDay < 1 || r.CallsPerDay > 1000 || r.MaxAttempts < 1 || r.MaxAttempts > 5 {
		return fmt.Errorf("invalid runner limits")
	}
	for _, p := range []string{r.Binary, r.AgentDir} {
		if p != "" && !filepath.IsAbs(p) {
			return fmt.Errorf("runner paths must be absolute")
		}
	}
	if c.QuietSeconds < 0 || c.MaxWaitSeconds < c.QuietSeconds || c.MaxWaitSeconds > 3600 || c.BatchSize < 1 || c.BatchSize > 16 || c.EvidenceRetentionDays < 1 {
		return fmt.Errorf("invalid batching/retention limits")
	}
	for _, s := range c.CaptureScopes {
		if s.Harness != "pi" && s.Harness != "claude" && s.Harness != "codex" {
			return fmt.Errorf("unsupported harness %q", s.Harness)
		}
		if !filepath.IsAbs(s.Directory) || len(s.Projects) == 0 {
			return fmt.Errorf("capture scope needs an absolute directory and approved projects")
		}
		for _, p := range s.Projects {
			if !filepath.IsAbs(p) {
				return fmt.Errorf("approved project must be absolute")
			}
		}
	}
	return nil
}

// Package assist lets Refinery ask a model to refine a recipe draft. It is
// optional and off by default: with no provider configured nothing here runs.
//
// Providers: any OpenAI-compatible endpoint (including local servers such as
// Ollama or LM Studio), the Anthropic API, or the user's own logged-in
// `claude` / `codex` command, which is how a ChatGPT or Claude subscription is
// used. Refinery never stores or reuses a vendor login token; API keys are
// kept in the OS keychain or read from an environment variable the user names,
// never in settings, recipes, backups or logs.
//
// A provider only returns text. The caller validates that text, and nothing
// it contains is applied to data.
package assist

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Kind selects a provider adapter.
type Kind string

const (
	KindOpenAI    Kind = "openai"
	KindAnthropic Kind = "anthropic"
	KindCLI       Kind = "cli"
)

const (
	defaultOpenAIURL    = "https://api.openai.com/v1"
	defaultAnthropicURL = "https://api.anthropic.com"
	requestTimeout      = 240 * time.Second
	maxReplyBytes       = 1 << 20
)

// Settings holds everything needed to reach a provider except its key.
type Settings struct {
	// Kind is empty when the assistant is not configured.
	Kind Kind `json:"kind"`
	// Model is required for the API kinds and optional for cli.
	Model string `json:"model,omitempty"`
	// BaseURL overrides the provider's address, for local or proxied servers.
	BaseURL string `json:"baseUrl,omitempty"`
	// KeyEnv names an environment variable holding the API key, used when no
	// key is stored in the keychain. The key itself is never in settings.
	KeyEnv string `json:"keyEnv,omitempty"`
	// Command is "claude" or "codex" for the cli kind. Nothing else is allowed.
	Command string `json:"command,omitempty"`
	// LocalOnly refuses any provider that sends data off this machine.
	LocalOnly bool `json:"localOnly,omitempty"`
}

// Configured reports whether a provider is selected.
func (s Settings) Configured() bool { return s.Kind != "" }

// Local reports whether the provider keeps data on this machine: an
// OpenAI-compatible server on a loopback address. A CLI provider always counts
// as not local, because the vendor's CLI contacts the vendor.
func (s Settings) Local() bool {
	if s.Kind != KindOpenAI {
		return false
	}
	u, err := url.Parse(s.baseURL())
	if err != nil {
		return false
	}
	host := u.Hostname()
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (s Settings) baseURL() string {
	if s.BaseURL != "" {
		return strings.TrimRight(s.BaseURL, "/")
	}
	if s.Kind == KindAnthropic {
		return defaultAnthropicURL
	}
	return defaultOpenAIURL
}

// Validate checks the settings without contacting anything.
func (s Settings) Validate() error {
	switch s.Kind {
	case "":
		return nil
	case KindOpenAI, KindAnthropic:
		if strings.TrimSpace(s.Model) == "" {
			return errors.New("choose a model")
		}
		u, err := url.Parse(s.baseURL())
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
			return errors.New("the base URL must be an http(s) address without credentials")
		}
	case KindCLI:
		if s.Command != "claude" && s.Command != "codex" {
			return errors.New(`the command must be "claude" or "codex"`)
		}
	default:
		return fmt.Errorf("unknown provider kind %q", s.Kind)
	}
	if s.KeyEnv != "" && strings.ContainsAny(s.KeyEnv, "= \t") {
		return errors.New("key environment variable must be a name, not a value")
	}
	if s.LocalOnly && !s.Local() {
		return errors.New("local-only mode allows only an OpenAI-compatible server on this machine")
	}
	return nil
}

// Request is exactly what is sent to a provider.
type Request struct {
	System string `json:"system"`
	Prompt string `json:"prompt"`
}

// Provider returns a model's text reply.
type Provider interface {
	Complete(ctx context.Context, req Request) (string, error)
	// Describe names the provider and model for display. It never includes a key.
	Describe() string
}

// New builds the provider for settings. keys supplies stored API keys.
func New(s Settings, keys KeyStore) (Provider, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	switch s.Kind {
	case KindOpenAI, KindAnthropic:
		key := lookupKey(s, keys)
		if key == "" && !s.Local() {
			return nil, errors.New("no API key: store one in Settings or set the environment variable named in Key variable")
		}
		return &apiProvider{settings: s, key: key, client: noRedirectClient()}, nil
	case KindCLI:
		return &cliProvider{command: s.Command, model: s.Model}, nil
	}
	return nil, errors.New("no provider is configured")
}

func lookupKey(s Settings, keys KeyStore) string {
	if keys != nil {
		if key, err := keys.Get(s.Kind); err == nil && key != "" {
			return key
		}
	}
	if s.KeyEnv != "" {
		return os.Getenv(s.KeyEnv)
	}
	return ""
}

// noRedirectClient never follows redirects, so a key cannot be forwarded to
// another host.
func noRedirectClient() *http.Client {
	return &http.Client{
		Timeout:       requestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

type apiProvider struct {
	settings Settings
	key      string
	client   *http.Client
}

func (p *apiProvider) Describe() string {
	where := "api"
	if p.settings.Local() {
		where = "local"
	}
	return fmt.Sprintf("%s (%s, %s)", p.settings.Kind, p.settings.Model, where)
}

func (p *apiProvider) Complete(ctx context.Context, req Request) (string, error) {
	var (
		endpoint string
		body     any
		headers  = map[string]string{"Content-Type": "application/json"}
	)
	base := p.settings.baseURL()
	if p.settings.Kind == KindAnthropic {
		endpoint = base + "/v1/messages"
		body = map[string]any{
			"model": p.settings.Model, "max_tokens": 8192, "system": req.System,
			"messages": []map[string]string{{"role": "user", "content": req.Prompt}},
		}
		headers["x-api-key"] = p.key
		headers["anthropic-version"] = "2023-06-01"
	} else {
		endpoint = base + "/chat/completions"
		body = map[string]any{
			"model": p.settings.Model,
			"messages": []map[string]string{
				{"role": "system", "content": req.System},
				{"role": "user", "content": req.Prompt},
			},
		}
		if p.key != "" {
			headers["Authorization"] = "Bearer " + p.key
		}
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	for k, v := range headers {
		httpReq.Header.Set(k, v)
	}
	resp, err := p.client.Do(httpReq)
	if err != nil {
		return "", p.scrub(fmt.Errorf("could not reach the provider: %w", errors.Unwrap(err)))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxReplyBytes))
	if err != nil {
		return "", p.scrub(err)
	}
	if resp.StatusCode/100 != 2 {
		return "", p.scrub(fmt.Errorf("the provider answered %d: %s", resp.StatusCode, providerMessage(raw)))
	}
	text, err := replyText(p.settings.Kind, raw)
	if err != nil {
		return "", err
	}
	return text, nil
}

func replyText(kind Kind, raw []byte) (string, error) {
	if kind == KindAnthropic {
		var reply struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		}
		if err := json.Unmarshal(raw, &reply); err != nil {
			return "", errors.New("the provider sent an unreadable reply")
		}
		var out strings.Builder
		for _, block := range reply.Content {
			if block.Type == "text" {
				out.WriteString(block.Text)
			}
		}
		if out.Len() == 0 {
			return "", errors.New("the provider sent an empty reply")
		}
		return out.String(), nil
	}
	var reply struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil || len(reply.Choices) == 0 || reply.Choices[0].Message.Content == "" {
		return "", errors.New("the provider sent an empty or unreadable reply")
	}
	return reply.Choices[0].Message.Content, nil
}

// providerMessage extracts a short error message from an error body.
func providerMessage(raw []byte) string {
	var shaped struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &shaped) == nil && shaped.Error.Message != "" {
		return shaped.Error.Message
	}
	return strings.TrimSpace(string(raw))
}

// scrub removes the key from an error and bounds its length, so neither the
// key nor a long echoed body reaches the UI or the log.
func (p *apiProvider) scrub(err error) error {
	msg := err.Error()
	if p.key != "" {
		msg = strings.ReplaceAll(msg, p.key, "***")
	}
	if len(msg) > 300 {
		msg = msg[:300] + "…"
	}
	return errors.New(msg)
}

// cliProvider runs the user's own logged-in CLI. It must not be able to touch
// files or run commands, so claude runs with every tool removed and codex in a
// read-only sandbox, both in an empty scratch directory. Codex has no switch to
// remove its shell tool, so its isolation is weaker; see docs/ROADMAP.md.
type cliProvider struct {
	command string
	model   string
}

func (p *cliProvider) Describe() string {
	if p.model != "" {
		return fmt.Sprintf("%s CLI (%s)", p.command, p.model)
	}
	return p.command + " CLI"
}

func (p *cliProvider) Complete(ctx context.Context, req Request) (string, error) {
	path, err := exec.LookPath(p.command)
	if err != nil {
		return "", fmt.Errorf("%s is not installed or not on PATH", p.command)
	}
	scratch, err := os.MkdirTemp("", "refinery-assist-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(scratch)
	var args []string
	replyFile := ""
	switch p.command {
	case "claude":
		args = []string{"-p", "--tools", "", "--permission-mode", "dontAsk", "--no-session-persistence", "--output-format", "text"}
		if p.model != "" {
			args = append(args, "--model", p.model)
		}
	case "codex":
		replyFile = scratch + string(os.PathSeparator) + "reply.txt"
		args = []string{"exec", "--sandbox", "read-only", "--ephemeral", "--skip-git-repo-check", "--color", "never", "-o", replyFile}
		if p.model != "" {
			args = append(args, "-m", p.model)
		}
		args = append(args, "-")
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = scratch
	cmd.Stdin = strings.NewReader(req.System + "\n\n" + req.Prompt)
	var stdout, stderr limitedBuffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("%s did not answer in time", p.command)
		}
		return "", fmt.Errorf("%s failed: %s", p.command, firstLine(stderr.String(), err.Error()))
	}
	reply := stdout.String()
	if replyFile != "" {
		raw, err := os.ReadFile(replyFile)
		if err != nil {
			return "", errors.New("codex produced no reply")
		}
		reply = string(raw)
	}
	if strings.TrimSpace(reply) == "" {
		return "", fmt.Errorf("%s sent an empty reply", p.command)
	}
	return reply, nil
}

func firstLine(text, fallback string) string {
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			if len(line) > 200 {
				line = line[:200] + "…"
			}
			return line
		}
	}
	return fallback
}

// limitedBuffer keeps at most maxReplyBytes and discards the rest.
type limitedBuffer struct{ bytes.Buffer }

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := maxReplyBytes - b.Len(); room > 0 {
		b.Buffer.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

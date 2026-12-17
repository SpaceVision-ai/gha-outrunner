package outrunner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/actions/scaleset"
	"gopkg.in/yaml.v3"
)

// Config is the outrunner configuration file format.
type Config struct {
	URL       string                  `yaml:"url"`
	TokenFile string                  `yaml:"token_file"`
	GitHubApp *GitHubAppConfig        `yaml:"github_app,omitempty"`
	Runners   map[string]RunnerConfig `yaml:"runners"`
}

// GitHubAppConfig authenticates with a GitHub App installation instead of a
// PAT. The App mints short-lived installation tokens, so there is no
// long-lived credential to rotate.
type GitHubAppConfig struct {
	// ClientID is the App's client ID; the numeric App ID also works.
	ClientID       string `yaml:"client_id"`
	InstallationID int64  `yaml:"installation_id"`
	// PrivateKeyFile is the path to the App's private key in PEM format.
	PrivateKeyFile string `yaml:"private_key_file"`
}

func (a *GitHubAppConfig) validate() error {
	switch {
	case a.ClientID == "":
		return fmt.Errorf("github_app: client_id is required")
	case a.InstallationID <= 0:
		return fmt.Errorf("github_app: installation_id is required")
	case a.PrivateKeyFile == "":
		return fmt.Errorf("github_app: private_key_file is required")
	}
	return nil
}

// RunnerConfig defines a runner environment and the scale set it registers.
// The map key in Config.Runners is used as the scale set name.
// Exactly one of Docker, Libvirt, or Tart must be set.
// URL, TokenFile and GitHubApp are optional per-runner overrides; when empty
// the global Config values are used. At most one of TokenFile and GitHubApp
// may be set.
type RunnerConfig struct {
	URL        string           `yaml:"url,omitempty"`
	TokenFile  string           `yaml:"token_file,omitempty"`
	GitHubApp  *GitHubAppConfig `yaml:"github_app,omitempty"`
	Labels     []string         `yaml:"labels"`
	MaxRunners int              `yaml:"max_runners,omitempty"`
	Docker     *DockerImage     `yaml:"docker,omitempty"`
	Libvirt    *LibvirtImage    `yaml:"libvirt,omitempty"`
	Tart       *TartImage       `yaml:"tart,omitempty"`
}

// DockerMount defines a bind mount for a Docker container.
type DockerMount struct {
	Source   string `yaml:"source"`
	Target   string `yaml:"target"`
	ReadOnly bool   `yaml:"read_only"`
}

// TartMount defines a shared directory for a Tart VM.
// Name is passed as the --dir label; it becomes the subdirectory name
// under the mount point inside the guest.
type TartMount struct {
	Name     string `yaml:"name"`
	Source   string `yaml:"source"`
	ReadOnly bool   `yaml:"read_only"`
}

// LibvirtMount defines a virtiofs host directory share for a libvirt VM.
// The directory is exposed via virtiofs; the tag is derived from the source basename.
// On Windows guests, VirtioFsSvc mounts it automatically as a drive letter.
type LibvirtMount struct {
	Source string `yaml:"source"`
}

// DockerImage configures a Docker-based runner.
type DockerImage struct {
	Image     string        `yaml:"image"`
	RunnerCmd string        `yaml:"runner_cmd"`
	Mounts    []DockerMount `yaml:"mounts"`
}

// LibvirtImage configures a libvirt/QEMU-based runner.
type LibvirtImage struct {
	Path      string        `yaml:"path"`
	RunnerCmd string        `yaml:"runner_cmd"`
	Socket    string        `yaml:"socket"`
	CPUs      int           `yaml:"cpus"`
	MemoryMB  int           `yaml:"memory"`
	Mount     *LibvirtMount `yaml:"mount"`
}

// TartImage configures a Tart-based runner (macOS/Linux on Apple Silicon).
type TartImage struct {
	Image     string      `yaml:"image"` // OCI image or local VM name
	RunnerCmd string      `yaml:"runner_cmd"`
	CPUs      int         `yaml:"cpus"`
	MemoryMB  int         `yaml:"memory"`
	Mounts    []TartMount `yaml:"mounts"`
}

// ProviderType returns which provisioner backend this runner uses.
func (r *RunnerConfig) ProviderType() string {
	switch {
	case r.Docker != nil:
		return "docker"
	case r.Libvirt != nil:
		return "libvirt"
	case r.Tart != nil:
		return "tart"
	default:
		return ""
	}
}

// LoadConfig reads and parses a config file.
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	if len(cfg.Runners) == 0 {
		return nil, fmt.Errorf("no runners configured (uncomment the runners section in %s)", path)
	}

	if cfg.GitHubApp != nil {
		if cfg.TokenFile != "" {
			return nil, fmt.Errorf("token_file and github_app are mutually exclusive")
		}
		if err := cfg.GitHubApp.validate(); err != nil {
			return nil, err
		}
	}

	for name, runner := range cfg.Runners {
		if len(runner.Labels) == 0 {
			return nil, fmt.Errorf("runner %q: labels are required", name)
		}
		if runner.ProviderType() == "" {
			return nil, fmt.Errorf("runner %q: must specify docker, libvirt, or tart", name)
		}
		if runner.GitHubApp != nil {
			if runner.TokenFile != "" {
				return nil, fmt.Errorf("runner %q: token_file and github_app are mutually exclusive", name)
			}
			if err := runner.GitHubApp.validate(); err != nil {
				return nil, fmt.Errorf("runner %q: %w", name, err)
			}
		}

		// Apply defaults for libvirt runners
		if runner.Libvirt != nil {
			if runner.Libvirt.CPUs == 0 {
				runner.Libvirt.CPUs = 4
			}
			if runner.Libvirt.MemoryMB == 0 {
				runner.Libvirt.MemoryMB = 8192
			}
		}

		// Apply defaults for tart runners
		if runner.Tart != nil {
			if runner.Tart.CPUs == 0 {
				runner.Tart.CPUs = 4
			}
			if runner.Tart.MemoryMB == 0 {
				runner.Tart.MemoryMB = 8192
			}
		}

		cfg.Runners[name] = runner
	}

	return &cfg, nil
}

// ResolveToken determines the GitHub token using the following precedence:
//  1. flagToken (--token CLI flag)
//  2. GITHUB_TOKEN environment variable
//  3. $CREDENTIALS_DIRECTORY/github-token (systemd-creds)
//  4. token_file from config
func ResolveToken(flagToken string, cfg *Config) (string, error) {
	// 1-3. CLI flag, environment variable, systemd credentials
	if token := explicitToken(flagToken); token != "" {
		return token, nil
	}

	// 4. token_file from config
	if cfg.TokenFile != "" {
		data, err := os.ReadFile(cfg.TokenFile)
		if err != nil {
			return "", fmt.Errorf("read token_file %q: %w", cfg.TokenFile, err)
		}
		return strings.TrimSpace(string(data)), nil
	}

	return "", fmt.Errorf("no token provided (use --token, GITHUB_TOKEN env var, systemd-creds, or token_file in config)")
}

// explicitToken returns a token given outside the config file: the --token
// flag, the GITHUB_TOKEN environment variable, or systemd-creds, in that
// order. It returns "" when none is set.
func explicitToken(flagToken string) string {
	if flagToken != "" {
		return flagToken
	}
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		return token
	}
	if credDir := os.Getenv("CREDENTIALS_DIRECTORY"); credDir != "" {
		path := filepath.Join(credDir, "github-token")
		if data, err := os.ReadFile(path); err == nil {
			return strings.TrimSpace(string(data))
		}
	}
	return ""
}

// ResolveURL determines the GitHub URL using the following precedence:
//  1. flagURL (--url CLI flag)
//  2. url from config
func ResolveURL(flagURL string, cfg *Config) (string, error) {
	if flagURL != "" {
		return flagURL, nil
	}
	if cfg.URL != "" {
		return cfg.URL, nil
	}
	return "", fmt.Errorf("no URL provided (use --url flag or url in config)")
}

// ResolveRunnerURL returns the effective URL for a runner: the runner's own
// URL if set, otherwise the global URL resolved via ResolveURL.
func ResolveRunnerURL(flagURL string, cfg *Config, runner *RunnerConfig) (string, error) {
	if runner.URL != "" {
		return runner.URL, nil
	}
	return ResolveURL(flagURL, cfg)
}

// ResolveRunnerToken returns the effective token for a runner: if the runner
// has its own token_file it is read directly; otherwise the global token
// resolution chain is used.
func ResolveRunnerToken(flagToken string, cfg *Config, runner *RunnerConfig) (string, error) {
	if runner.TokenFile != "" {
		data, err := os.ReadFile(runner.TokenFile)
		if err != nil {
			return "", fmt.Errorf("read runner token_file %q: %w", runner.TokenFile, err)
		}
		return strings.TrimSpace(string(data)), nil
	}
	return ResolveToken(flagToken, cfg)
}

// Auth is the resolved credential for one runner: either a PAT (Token) or a
// GitHub App installation (App), never both.
type Auth struct {
	Token string
	App   *scaleset.GitHubAppAuth
}

// Kind names the credential type for logs: "github-app" or "pat".
func (a Auth) Kind() string {
	if a.App != nil {
		return "github-app"
	}
	return "pat"
}

// ResolveRunnerAuth returns the credential a runner authenticates with,
// using the following precedence:
//  1. the runner's own github_app
//  2. the runner's own token_file
//  3. a token given outside the config (--token, GITHUB_TOKEN, systemd-creds)
//  4. the global github_app
//  5. the global token_file
func ResolveRunnerAuth(flagToken string, cfg *Config, runner *RunnerConfig) (Auth, error) {
	if runner.GitHubApp != nil {
		return loadGitHubApp(runner.GitHubApp)
	}
	if runner.TokenFile == "" && cfg.GitHubApp != nil && explicitToken(flagToken) == "" {
		return loadGitHubApp(cfg.GitHubApp)
	}
	token, err := ResolveRunnerToken(flagToken, cfg, runner)
	if err != nil {
		return Auth{}, err
	}
	return Auth{Token: token}, nil
}

func loadGitHubApp(app *GitHubAppConfig) (Auth, error) {
	key, err := os.ReadFile(app.PrivateKeyFile)
	if err != nil {
		return Auth{}, fmt.Errorf("read github_app private_key_file %q: %w", app.PrivateKeyFile, err)
	}
	return Auth{App: &scaleset.GitHubAppAuth{
		ClientID:       app.ClientID,
		InstallationID: app.InstallationID,
		PrivateKey:     string(key),
	}}, nil
}

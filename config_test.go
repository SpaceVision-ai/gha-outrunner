package outrunner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	content := `url: https://github.com/org/repo
runners:
  linux:
    labels: [self-hosted, linux]
    docker:
      image: runner:latest
  windows:
    labels: [self-hosted, windows]
    libvirt:
      path: /tmp/win.qcow2
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	if len(cfg.Runners) != 2 {
		t.Fatalf("expected 2 runners, got %d", len(cfg.Runners))
	}

	linux, ok := cfg.Runners["linux"]
	if !ok {
		t.Fatal("expected linux runner")
	}
	if linux.Docker == nil {
		t.Error("expected docker config")
	}
	if len(linux.Labels) != 2 {
		t.Errorf("expected 2 labels, got %d", len(linux.Labels))
	}

	windows, ok := cfg.Runners["windows"]
	if !ok {
		t.Fatal("expected windows runner")
	}
	if windows.Libvirt == nil {
		t.Error("expected libvirt config")
	}
	// Check defaults applied
	if windows.Libvirt.CPUs != 4 {
		t.Errorf("expected default CPUs 4, got %d", windows.Libvirt.CPUs)
	}
	if windows.Libvirt.MemoryMB != 8192 {
		t.Errorf("expected default memory 8192, got %d", windows.Libvirt.MemoryMB)
	}
}

func TestLoadConfigMissingLabels(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	content := `runners:
  linux:
    docker:
      image: runner:latest
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := LoadConfig(path)
	if err == nil {
		t.Fatal("expected error for missing labels")
	}
}

func TestLoadConfigMissingProvider(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	content := `runners:
  linux:
    labels: [linux]
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := LoadConfig(path)
	if err == nil {
		t.Fatal("expected error for missing provider")
	}
}

func TestLoadConfigNoRunners(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	content := `runners: {}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := LoadConfig(path)
	if err == nil {
		t.Fatal("expected error for empty runners")
	}
	if !strings.Contains(err.Error(), "no runners configured") {
		t.Errorf("expected 'no runners configured' in error, got %q", err)
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	content := `url: https://github.com/org/repo
runners:
  tart-runner:
    labels: [macos]
    tart:
      image: base:latest
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	runner := cfg.Runners["tart-runner"]
	if runner.Tart.CPUs != 4 {
		t.Errorf("expected default CPUs 4, got %d", runner.Tart.CPUs)
	}
	if runner.Tart.MemoryMB != 8192 {
		t.Errorf("expected default memory 8192, got %d", runner.Tart.MemoryMB)
	}
}

func TestLoadConfigCustomValues(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	content := `url: https://github.com/org/repo
runners:
  beefy:
    labels: [linux]
    libvirt:
      path: /images/linux.qcow2
      cpus: 16
      memory: 32768
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	runner := cfg.Runners["beefy"]
	if runner.Libvirt.CPUs != 16 {
		t.Errorf("expected CPUs 16, got %d", runner.Libvirt.CPUs)
	}
	if runner.Libvirt.MemoryMB != 32768 {
		t.Errorf("expected memory 32768, got %d", runner.Libvirt.MemoryMB)
	}
}

func TestLoadConfigMaxRunners(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	content := `url: https://github.com/org/repo
runners:
  linux:
    labels: [linux]
    max_runners: 8
    docker:
      image: runner:latest
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	if cfg.Runners["linux"].MaxRunners != 8 {
		t.Errorf("expected max_runners 8, got %d", cfg.Runners["linux"].MaxRunners)
	}
}

func TestLoadConfigRunnerCmd(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	content := `url: https://github.com/org/repo
runners:
  linux:
    labels: [linux]
    docker:
      image: runner:latest
      runner_cmd: /custom/run.sh
  windows:
    labels: [windows]
    libvirt:
      path: /images/win.qcow2
      runner_cmd: 'C:\runner\run.cmd'
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	if cfg.Runners["linux"].Docker.RunnerCmd != "/custom/run.sh" {
		t.Errorf("expected /custom/run.sh, got %s", cfg.Runners["linux"].Docker.RunnerCmd)
	}
	if cfg.Runners["windows"].Libvirt.RunnerCmd != `C:\runner\run.cmd` {
		t.Errorf("expected C:\\runner\\run.cmd, got %s", cfg.Runners["windows"].Libvirt.RunnerCmd)
	}
}

func TestLoadConfigMounts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	content := `url: https://github.com/org/repo
runners:
  docker-runner:
    labels: [linux]
    docker:
      image: runner:latest
      mounts:
        - source: /var/cache/vcpkg
          target: /opt/vcpkg-cache
        - source: /var/cache/cargo
          target: /opt/cargo-cache
          read_only: true
  tart-runner:
    labels: [macos]
    tart:
      image: base:latest
      mounts:
        - name: vcpkg
          source: /var/cache/vcpkg
        - name: cargo
          source: /var/cache/cargo
          read_only: true
  windows-runner:
    labels: [windows]
    libvirt:
      path: /images/win.qcow2
      mount:
        source: /var/cache/vcpkg
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	// Docker mounts
	docker := cfg.Runners["docker-runner"].Docker
	if len(docker.Mounts) != 2 {
		t.Fatalf("expected 2 docker mounts, got %d", len(docker.Mounts))
	}
	if docker.Mounts[0].Source != "/var/cache/vcpkg" || docker.Mounts[0].Target != "/opt/vcpkg-cache" || docker.Mounts[0].ReadOnly {
		t.Errorf("unexpected docker mount[0]: %+v", docker.Mounts[0])
	}
	if docker.Mounts[1].Source != "/var/cache/cargo" || docker.Mounts[1].Target != "/opt/cargo-cache" || !docker.Mounts[1].ReadOnly {
		t.Errorf("unexpected docker mount[1]: %+v", docker.Mounts[1])
	}

	// Tart mounts
	tart := cfg.Runners["tart-runner"].Tart
	if len(tart.Mounts) != 2 {
		t.Fatalf("expected 2 tart mounts, got %d", len(tart.Mounts))
	}
	if tart.Mounts[0].Name != "vcpkg" || tart.Mounts[0].Source != "/var/cache/vcpkg" || tart.Mounts[0].ReadOnly {
		t.Errorf("unexpected tart mount[0]: %+v", tart.Mounts[0])
	}
	if tart.Mounts[1].Name != "cargo" || tart.Mounts[1].Source != "/var/cache/cargo" || !tart.Mounts[1].ReadOnly {
		t.Errorf("unexpected tart mount[1]: %+v", tart.Mounts[1])
	}

	// Libvirt mount
	libvirt := cfg.Runners["windows-runner"].Libvirt
	if libvirt.Mount == nil {
		t.Fatal("expected libvirt mount")
	}
	if libvirt.Mount.Source != "/var/cache/vcpkg" {
		t.Errorf("unexpected libvirt mount source: %s", libvirt.Mount.Source)
	}
}

func TestLoadConfigNoMounts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	content := `url: https://github.com/org/repo
runners:
  linux:
    labels: [linux]
    docker:
      image: runner:latest
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	if mounts := cfg.Runners["linux"].Docker.Mounts; len(mounts) != 0 {
		t.Errorf("expected no mounts, got %d", len(mounts))
	}
}

func TestLoadConfigInvalidYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	if err := os.WriteFile(path, []byte("{{invalid yaml"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := LoadConfig(path)
	if err == nil {
		t.Fatal("expected error for invalid YAML")
	}
}

func TestLoadConfigFileNotFound(t *testing.T) {
	_, err := LoadConfig("/nonexistent/path/config.yml")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestLoadConfigURLAndTokenFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	content := `url: https://github.com/myorg
token_file: /etc/outrunner/token
runners:
  linux:
    labels: [linux]
    docker:
      image: runner:latest
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	if cfg.URL != "https://github.com/myorg" {
		t.Errorf("expected URL https://github.com/myorg, got %s", cfg.URL)
	}
	if cfg.TokenFile != "/etc/outrunner/token" {
		t.Errorf("expected token_file /etc/outrunner/token, got %s", cfg.TokenFile)
	}
}

func TestResolveToken(t *testing.T) {
	t.Run("flag takes precedence", func(t *testing.T) {
		token, err := ResolveToken("flag-token", &Config{TokenFile: "/nonexistent"})
		if err != nil {
			t.Fatal(err)
		}
		if token != "flag-token" {
			t.Errorf("expected flag-token, got %s", token)
		}
	})

	t.Run("env var", func(t *testing.T) {
		t.Setenv("GITHUB_TOKEN", "env-token")
		token, err := ResolveToken("", &Config{})
		if err != nil {
			t.Fatal(err)
		}
		if token != "env-token" {
			t.Errorf("expected env-token, got %s", token)
		}
	})

	t.Run("credentials directory", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "github-token"), []byte("  cred-token\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("CREDENTIALS_DIRECTORY", dir)
		t.Setenv("GITHUB_TOKEN", "")
		token, err := ResolveToken("", &Config{})
		if err != nil {
			t.Fatal(err)
		}
		if token != "cred-token" {
			t.Errorf("expected cred-token, got %q", token)
		}
	})

	t.Run("token file", func(t *testing.T) {
		dir := t.TempDir()
		tokenPath := filepath.Join(dir, "token")
		if err := os.WriteFile(tokenPath, []byte("file-token\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("GITHUB_TOKEN", "")
		t.Setenv("CREDENTIALS_DIRECTORY", "")
		token, err := ResolveToken("", &Config{TokenFile: tokenPath})
		if err != nil {
			t.Fatal(err)
		}
		if token != "file-token" {
			t.Errorf("expected file-token, got %q", token)
		}
	})

	t.Run("nothing configured", func(t *testing.T) {
		t.Setenv("GITHUB_TOKEN", "")
		t.Setenv("CREDENTIALS_DIRECTORY", "")
		_, err := ResolveToken("", &Config{})
		if err == nil {
			t.Fatal("expected error when no token source available")
		}
	})
}

func TestResolveURL(t *testing.T) {
	t.Run("flag takes precedence", func(t *testing.T) {
		url, err := ResolveURL("https://flag.com", &Config{URL: "https://config.com"})
		if err != nil {
			t.Fatal(err)
		}
		if url != "https://flag.com" {
			t.Errorf("expected https://flag.com, got %s", url)
		}
	})

	t.Run("config fallback", func(t *testing.T) {
		url, err := ResolveURL("", &Config{URL: "https://config.com"})
		if err != nil {
			t.Fatal(err)
		}
		if url != "https://config.com" {
			t.Errorf("expected https://config.com, got %s", url)
		}
	})

	t.Run("nothing configured", func(t *testing.T) {
		_, err := ResolveURL("", &Config{})
		if err == nil {
			t.Fatal("expected error when no URL source available")
		}
	})
}

func TestLoadConfigPerRunnerURL(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	content := `url: https://github.com/org/repo-a
runners:
  linux:
    labels: [linux]
    docker:
      image: runner:latest
  windows:
    url: https://github.com/org/repo-b
    token_file: /tmp/token-b
    labels: [windows]
    libvirt:
      path: /tmp/win.qcow2
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	linux := cfg.Runners["linux"]
	if linux.URL != "" {
		t.Errorf("expected empty per-runner URL for linux, got %s", linux.URL)
	}

	windows := cfg.Runners["windows"]
	if windows.URL != "https://github.com/org/repo-b" {
		t.Errorf("expected per-runner URL for windows, got %s", windows.URL)
	}
	if windows.TokenFile != "/tmp/token-b" {
		t.Errorf("expected per-runner token_file for windows, got %s", windows.TokenFile)
	}
}

func TestLoadConfigNoURLAnywhere(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	content := `runners:
  linux:
    labels: [linux]
    docker:
      image: runner:latest
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	// LoadConfig should succeed — URL validation happens at resolve time
	// so that --url flag users are not broken.
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	// But resolving the URL without a flag should fail.
	runner := cfg.Runners["linux"]
	_, err = ResolveRunnerURL("", cfg, &runner)
	if err == nil {
		t.Fatal("expected error when no URL is set globally, per-runner, or via flag")
	}
}

func TestLoadConfigPerRunnerURLWithoutGlobal(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")

	content := `runners:
  linux:
    url: https://github.com/org/repo-a
    labels: [linux]
    docker:
      image: runner:latest
  windows:
    url: https://github.com/org/repo-b
    labels: [windows]
    libvirt:
      path: /tmp/win.qcow2
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.URL != "" {
		t.Errorf("expected empty global URL, got %s", cfg.URL)
	}
	if cfg.Runners["linux"].URL != "https://github.com/org/repo-a" {
		t.Errorf("unexpected linux URL: %s", cfg.Runners["linux"].URL)
	}
}

func TestResolveRunnerURL(t *testing.T) {
	cfg := &Config{URL: "https://github.com/global"}

	t.Run("runner override", func(t *testing.T) {
		runner := &RunnerConfig{URL: "https://github.com/override"}
		url, err := ResolveRunnerURL("", cfg, runner)
		if err != nil {
			t.Fatal(err)
		}
		if url != "https://github.com/override" {
			t.Errorf("expected override URL, got %s", url)
		}
	})

	t.Run("falls back to global", func(t *testing.T) {
		runner := &RunnerConfig{}
		url, err := ResolveRunnerURL("", cfg, runner)
		if err != nil {
			t.Fatal(err)
		}
		if url != "https://github.com/global" {
			t.Errorf("expected global URL, got %s", url)
		}
	})

	t.Run("runner URL beats flag", func(t *testing.T) {
		runner := &RunnerConfig{URL: "https://github.com/override"}
		url, err := ResolveRunnerURL("https://github.com/flag", cfg, runner)
		if err != nil {
			t.Fatal(err)
		}
		if url != "https://github.com/override" {
			t.Errorf("expected runner URL to take precedence over flag, got %s", url)
		}
	})
}

func TestResolveRunnerToken(t *testing.T) {
	t.Run("runner token_file override", func(t *testing.T) {
		dir := t.TempDir()
		tokenPath := filepath.Join(dir, "token")
		if err := os.WriteFile(tokenPath, []byte("runner-token\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("GITHUB_TOKEN", "env-token")

		runner := &RunnerConfig{TokenFile: tokenPath}
		token, err := ResolveRunnerToken("flag-token", &Config{}, runner)
		if err != nil {
			t.Fatal(err)
		}
		if token != "runner-token" {
			t.Errorf("expected runner-token, got %s", token)
		}
	})

	t.Run("falls back to global chain", func(t *testing.T) {
		t.Setenv("GITHUB_TOKEN", "env-token")
		runner := &RunnerConfig{}
		token, err := ResolveRunnerToken("", &Config{}, runner)
		if err != nil {
			t.Fatal(err)
		}
		if token != "env-token" {
			t.Errorf("expected env-token, got %s", token)
		}
	})
}

func TestProviderType(t *testing.T) {
	tests := []struct {
		name   string
		runner RunnerConfig
		want   string
	}{
		{"docker", RunnerConfig{Docker: &DockerImage{Image: "x"}}, "docker"},
		{"libvirt", RunnerConfig{Libvirt: &LibvirtImage{Path: "x"}}, "libvirt"},
		{"tart", RunnerConfig{Tart: &TartImage{Image: "x"}}, "tart"},
		{"empty", RunnerConfig{}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.runner.ProviderType()
			if got != tt.want {
				t.Errorf("ProviderType() = %q, want %q", got, tt.want)
			}
		})
	}
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadConfigGitHubApp(t *testing.T) {
	path := writeConfig(t, `url: https://github.com/org
github_app:
  client_id: Iv23abc
  installation_id: 42
  private_key_file: /etc/outrunner/app.pem
runners:
  linux:
    labels: [self-hosted]
    github_app:
      client_id: "12345"
      installation_id: 7
      private_key_file: /etc/outrunner/other.pem
    docker:
      image: runner:latest
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	want := GitHubAppConfig{ClientID: "Iv23abc", InstallationID: 42, PrivateKeyFile: "/etc/outrunner/app.pem"}
	if cfg.GitHubApp == nil || *cfg.GitHubApp != want {
		t.Errorf("global github_app = %+v, want %+v", cfg.GitHubApp, want)
	}
	runnerApp := cfg.Runners["linux"].GitHubApp
	if runnerApp == nil || runnerApp.ClientID != "12345" || runnerApp.InstallationID != 7 {
		t.Errorf("runner github_app = %+v", runnerApp)
	}
}

func TestLoadConfigGitHubAppInvalid(t *testing.T) {
	const runners = `runners:
  linux:
    labels: [self-hosted]
    docker:
      image: runner:latest
`
	const app = `github_app:
  client_id: Iv23abc
  installation_id: 42
  private_key_file: /etc/outrunner/app.pem
`
	tests := []struct {
		name, content, wantErr string
	}{
		{"global with token_file", "token_file: /t\n" + app + runners, "mutually exclusive"},
		{"missing client_id", "github_app:\n  installation_id: 42\n  private_key_file: /k\n" + runners, "client_id is required"},
		{"missing installation_id", "github_app:\n  client_id: Iv23abc\n  private_key_file: /k\n" + runners, "installation_id is required"},
		{"missing private_key_file", "github_app:\n  client_id: Iv23abc\n  installation_id: 42\n" + runners, "private_key_file is required"},
		{"runner with token_file", `runners:
  linux:
    labels: [self-hosted]
    token_file: /t
    github_app:
      client_id: Iv23abc
      installation_id: 42
      private_key_file: /k
    docker:
      image: runner:latest
`, `runner "linux": token_file and github_app are mutually exclusive`},
		{"runner incomplete", `runners:
  linux:
    labels: [self-hosted]
    github_app:
      client_id: Iv23abc
    docker:
      image: runner:latest
`, `runner "linux": github_app: installation_id is required`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := LoadConfig(writeConfig(t, tt.content))
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestResolveRunnerAuth(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	globalKey := write("global.pem", "GLOBAL-KEY")
	runnerKey := write("runner.pem", "RUNNER-KEY")
	globalToken := write("global-token", "global-token\n")
	runnerToken := write("runner-token", "runner-token\n")

	globalApp := &GitHubAppConfig{ClientID: "global-app", InstallationID: 1, PrivateKeyFile: globalKey}
	runnerApp := &GitHubAppConfig{ClientID: "runner-app", InstallationID: 2, PrivateKeyFile: runnerKey}

	tests := []struct {
		name      string
		flag, env string
		cfg       Config
		runner    RunnerConfig
		wantToken string
		wantApp   string // ClientID
		wantKey   string
	}{
		{name: "runner app beats everything", flag: "flag-token", cfg: Config{GitHubApp: globalApp}, runner: RunnerConfig{GitHubApp: runnerApp}, wantApp: "runner-app", wantKey: "RUNNER-KEY"},
		{name: "runner token_file beats global app", cfg: Config{GitHubApp: globalApp}, runner: RunnerConfig{TokenFile: runnerToken}, wantToken: "runner-token"},
		{name: "flag beats global app", flag: "flag-token", cfg: Config{GitHubApp: globalApp}, wantToken: "flag-token"},
		{name: "env beats global app", env: "env-token", cfg: Config{GitHubApp: globalApp}, wantToken: "env-token"},
		{name: "global app", cfg: Config{GitHubApp: globalApp}, wantApp: "global-app", wantKey: "GLOBAL-KEY"},
		{name: "global token_file", cfg: Config{TokenFile: globalToken}, wantToken: "global-token"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("GITHUB_TOKEN", tt.env)
			t.Setenv("CREDENTIALS_DIRECTORY", "")
			auth, err := ResolveRunnerAuth(tt.flag, &tt.cfg, &tt.runner)
			if err != nil {
				t.Fatal(err)
			}
			if auth.Token != tt.wantToken {
				t.Errorf("Token = %q, want %q", auth.Token, tt.wantToken)
			}
			switch {
			case tt.wantApp == "" && auth.App != nil:
				t.Errorf("App = %+v, want nil", auth.App)
			case tt.wantApp != "" && auth.App == nil:
				t.Errorf("App = nil, want %s", tt.wantApp)
			case tt.wantApp != "":
				if auth.App.ClientID != tt.wantApp || auth.App.PrivateKey != tt.wantKey {
					t.Errorf("App = {%s, key %q}, want {%s, key %q}", auth.App.ClientID, auth.App.PrivateKey, tt.wantApp, tt.wantKey)
				}
				if auth.Kind() != "github-app" {
					t.Errorf("Kind = %s", auth.Kind())
				}
			}
		})
	}

	t.Run("missing private key file", func(t *testing.T) {
		t.Setenv("GITHUB_TOKEN", "")
		t.Setenv("CREDENTIALS_DIRECTORY", "")
		app := &GitHubAppConfig{ClientID: "a", InstallationID: 1, PrivateKeyFile: filepath.Join(dir, "missing.pem")}
		_, err := ResolveRunnerAuth("", &Config{GitHubApp: app}, &RunnerConfig{})
		if err == nil || !strings.Contains(err.Error(), "private_key_file") {
			t.Fatalf("err = %v, want private_key_file error", err)
		}
	})
}

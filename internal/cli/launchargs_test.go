package cli

import (
	"reflect"
	"testing"

	"winc/internal/config"
)

func TestLaunchArgsPermissionMode(t *testing.T) {
	defer func() { agentPassthrough = nil }()
	search := []string{"--mcp-config", "x.json"}
	cases := []struct {
		mode, app  string
		pass, want []string
	}{
		{"allow_bypass", "claude", nil, []string{"--mcp-config", "x.json", "--allow-dangerously-skip-permissions"}},
		{"bypass", "claude", nil, []string{"--mcp-config", "x.json", "--dangerously-skip-permissions"}},
		{"default", "claude", nil, []string{"--mcp-config", "x.json"}},
		{"bogus", "claude", nil, []string{"--mcp-config", "x.json"}},
		{"bypass", "opencode", nil, []string{"--mcp-config", "x.json"}},
		// passthrough comes last; an explicit permission flag there wins over the config
		{"allow_bypass", "claude", []string{"--continue"}, []string{"--mcp-config", "x.json", "--allow-dangerously-skip-permissions", "--continue"}},
		{"allow_bypass", "claude", []string{"--permission-mode", "plan"}, []string{"--mcp-config", "x.json", "--permission-mode", "plan"}},
		{"bypass", "claude", []string{"--allow-dangerously-skip-permissions"}, []string{"--mcp-config", "x.json", "--allow-dangerously-skip-permissions"}},
	}
	for _, c := range cases {
		cfg := &config.Config{Claude: config.Claude{PermissionMode: c.mode}}
		agentPassthrough = c.pass
		if got := launchArgs(cfg, c.app, search); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s/%s %v: got %v want %v", c.mode, c.app, c.pass, got, c.want)
		}
	}
}

func TestStartPassthroughAfterDoubleDash(t *testing.T) {
	defer func() { agentPassthrough = nil }()
	t.Setenv("WINC_HOME", t.TempDir())
	// parse only: an unknown app returns before any launch work
	cmdStart([]string{"nosuchapp", "--", "--continue", "--multi"})
	if want := []string{"--continue", "--multi"}; !reflect.DeepEqual(agentPassthrough, want) {
		t.Errorf("passthrough = %v, want %v", agentPassthrough, want)
	}
}

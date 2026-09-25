package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/tidwall/gjson"
)

func TestConfigure_usesSDKBilling_whenTransportUserAgentIsCLI(t *testing.T) {
	// Given: the reference uses a CLI transport UA with sdk-cli billing.
	currentConfig.Store(nil)
	t.Cleanup(func() { currentConfig.Store(nil) })
	config, err := json.Marshal(lifecycleRequest{ConfigYAML: []byte(`claude_code_user_agent: "claude-cli/2.1.280 (external, cli)"`)})
	if err != nil {
		t.Fatal(err)
	}
	if err := configure(config); err != nil {
		t.Fatal(err)
	}
	req := newTransformRequest(
		`{"system":"You are OpenCode.\n\nKeep tool instructions.","messages":[{"role":"user","content":"hello"}]}`,
		http.Header{"User-Agent": {"opencode/1.14.3"}},
	)
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}

	// When
	envelope, err := interceptAfter(raw)
	if err != nil {
		t.Fatal(err)
	}
	response := unwrapInterceptResponse(t, envelope)

	// Then
	billing := gjson.GetBytes(response.Body, "system.0.text").String()
	if !strings.Contains(billing, "cc_version=2.1.280.") || !strings.Contains(billing, "cc_entrypoint=sdk-cli;") {
		t.Fatalf("billing = %q, want configured version with sdk-cli entrypoint", billing)
	}
}

func TestConfigure_extractsBillingIdentity_whenClaudeCodeUserAgentIsCanonical(t *testing.T) {
	// Given
	currentConfig.Store(nil)
	t.Cleanup(func() { currentConfig.Store(nil) })
	request, errMarshal := json.Marshal(lifecycleRequest{ConfigYAML: []byte(`claude_code_user_agent: "claude-cli/2.1.220 (external, sdk-cli)"`)})
	if errMarshal != nil {
		t.Fatalf("marshal lifecycle request: %v", errMarshal)
	}

	// When
	errConfigure := configure(request)

	// Then
	if errConfigure != nil {
		t.Fatalf("configure() error = %v", errConfigure)
	}
	if got := loadConfig().version; got != "2.1.220" {
		t.Fatalf("configured version = %q, want %q", got, "2.1.220")
	}
	if got := loadConfig().entrypoint; got != "sdk-cli" {
		t.Fatalf("configured entrypoint = %q, want %q", got, "sdk-cli")
	}
}

func TestConfigure_keepsDefaultVersion_whenClaudeCodeUserAgentIsInvalid(t *testing.T) {
	// Given
	currentConfig.Store(nil)
	t.Cleanup(func() { currentConfig.Store(nil) })
	request, errMarshal := json.Marshal(lifecycleRequest{ConfigYAML: []byte(`claude_code_user_agent: "claude-cli/2.1.220;cc_entrypoint=attacker (external, cli)"`)})
	if errMarshal != nil {
		t.Fatalf("marshal lifecycle request: %v", errMarshal)
	}

	// When
	errConfigure := configure(request)

	// Then
	if errConfigure != nil {
		t.Fatalf("configure() error = %v", errConfigure)
	}
	if got := loadConfig().version; got != defaultConfig().version {
		t.Fatalf("configured version = %q, want default %q", got, defaultConfig().version)
	}
}

func TestDefaultConfig_pinsCLIProxyAPIFallbackBaseline(t *testing.T) {
	// Given / When
	cfg := defaultConfig()

	// Then — must track CLIProxyAPI's claude-header-defaults fallback baseline
	// (upstream df7e04e). Bump this together with defaultClaudeCodeUserAgent.
	if cfg.version != "2.1.258" {
		t.Fatalf("default version = %q, want %q", cfg.version, "2.1.258")
	}
	if cfg.entrypoint != "sdk-cli" {
		t.Fatalf("default entrypoint = %q, want %q", cfg.entrypoint, "sdk-cli")
	}
}

func TestConfigure_keepsBuiltInOpencodeGate_whenConfigOmitsOrStaleRegex(t *testing.T) {
	cases := []struct {
		name       string
		yamlConfig string
	}{
		{
			name:       "fresh install carries only the enabled switch",
			yamlConfig: "enabled: true\n",
		},
		{
			name:       "config written before the regex was built in still carries the key",
			yamlConfig: "opencode_ua_regex: \"(?i)^notopencode/\"\n",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			// Given
			currentConfig.Store(nil)
			t.Cleanup(func() { currentConfig.Store(nil) })
			request, errMarshal := json.Marshal(lifecycleRequest{ConfigYAML: []byte(testCase.yamlConfig)})
			if errMarshal != nil {
				t.Fatalf("marshal lifecycle request: %v", errMarshal)
			}

			// When
			errConfigure := configure(request)

			// Then — the built-in gate applies regardless of the config content.
			if errConfigure != nil {
				t.Fatalf("configure() error = %v", errConfigure)
			}
			if !opencodeUAPattern.MatchString("opencode/1.14.3") {
				t.Fatal("built-in opencode UA gate no longer matches an opencode User-Agent")
			}
			if opencodeUAPattern.MatchString("notopencode/1.0") {
				t.Fatal("config-provided regex must not override the built-in opencode UA gate")
			}
		})
	}
}

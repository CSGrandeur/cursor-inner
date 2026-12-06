package geminilaunch

import (
	"strings"
	"testing"
)

func TestArgsAvoidBlockedGeminiSwitches(t *testing.T) {
	if got := Args(""); got != nil {
		t.Fatalf("empty proxy want nil, got %v", got)
	}
	args := Args("http://127.0.0.1:49800")
	joined := strings.Join(args, " ")
	for _, forbidden := range []string{"--proxy-server", "--proxy-pac-url", "--remote-debugging-port"} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("Args contains blocked Gemini switch %s: %v", forbidden, args)
		}
	}
	for _, required := range []string{"--disable-quic", "--use-env-proxy", "--env-proxy-url=http://127.0.0.1:49800", "--force-webrtc-ip-handling-policy=disable_non_proxied_udp", "--force-renderer-accessibility"} {
		if !strings.Contains(joined, required) {
			t.Fatalf("Args missing %s: %v", required, args)
		}
	}
}

func TestRoutedShouldRestartAndOwnedBy(t *testing.T) {
	p1 := "http://127.0.0.1:49800"
	p2 := "http://127.0.0.1:49801"
	cmdRouted := `"/opt/Google/Gemini/app-1.24.1/Gemini.exe" ` + strings.Join(Args(p1), " ")
	cmdChild := `"/opt/Google/Gemini/app-1.24.1/Gemini.exe" --type=renderer`
	cmdBare := `"/opt/Google/Gemini/app-1.24.1/Gemini.exe"`

	if !Routed(cmdRouted, p1) {
		t.Fatalf("expected routed for %s", cmdRouted)
	}
	if Routed(cmdRouted, p2) {
		t.Fatal("different port must not match Routed")
	}
	if ShouldRestart([]string{cmdRouted, cmdChild}, p1) {
		t.Fatal("already routed main process must not restart")
	}
	if !ShouldRestart([]string{cmdBare, cmdChild}, p1) {
		t.Fatal("bare main process must restart to apply proxy")
	}
	if !ShouldRestart([]string{cmdRouted}, "") {
		t.Fatal("disabling proxy must restart managed process")
	}
	if ShouldRestart([]string{cmdBare}, "") {
		t.Fatal("bare process with empty proxy must not restart")
	}
	if !OwnedBy([]string{cmdRouted}, p1) || OwnedBy([]string{cmdRouted}, p2) || OwnedBy([]string{cmdBare}, p1) {
		t.Fatal("OwnedBy mismatch")
	}
	if hasArg(cmdRouted, "") {
		t.Fatal("empty arg must return false without looping")
	}
	if Routed(cmdRouted+" --proxy-server http://127.0.0.1:9999", p1) {
		t.Fatal("space-separated --proxy-server must be rejected as conflict")
	}
}

func TestEnvInjectsNodeAndCurlProxyVars(t *testing.T) {
	env := Env("http://127.0.0.1:49800", []string{"ELECTRON_RUN_AS_NODE=1", "PATH=/usr/bin"})
	joined := "\n" + strings.Join(env, "\n") + "\n"
	if strings.Contains(joined, "ELECTRON_RUN_AS_NODE") {
		t.Fatal("ELECTRON_RUN_AS_NODE must be stripped")
	}
	for _, want := range []string{
		"\nHTTPS_PROXY=http://127.0.0.1:49800\n",
		"\nhttps_proxy=http://127.0.0.1:49800\n",
		"\nNODE_USE_ENV_PROXY=1\n",
		"\nNO_PROXY=",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("Env missing %q in %v", want, env)
		}
	}
}

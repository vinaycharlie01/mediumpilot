package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestMain lets the test binary act as the real program, so the end-to-end test
// covers the wiring and the stdio transport without a separate build.
func TestMain(m *testing.M) {
	if os.Getenv("MEDIUMPILOT_TEST_SERVE") == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}

func TestEndToEnd(t *testing.T) {
	home := t.TempDir()
	cmd := exec.Command(os.Args[0])
	cmd.Env = []string{"MEDIUMPILOT_TEST_SERVE=1", "HOME=" + home}
	var logs bytes.Buffer
	cmd.Stderr = &logs

	client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &sdk.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("%v\n%s", err, logs.String())
	}
	const body = "private words"
	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{
		Name: "medium_create_draft", Arguments: map[string]any{"title": "My Post", "content": body},
	})
	if err != nil || result.IsError {
		t.Fatalf("create: %+v, %v", result, err)
	}
	result, err = session.CallTool(t.Context(), &sdk.CallToolParams{Name: "medium_get_articles"})
	if err != nil || !result.IsError {
		t.Errorf("articles without a feed: %+v, %v", result, err)
	}
	if err := session.Close(); err != nil {
		t.Errorf("server did not stop cleanly: %v", err)
	}

	files, err := filepath.Glob(filepath.Join(home, ".mediumpilot", "drafts", "*-my-post-*.md"))
	if err != nil || len(files) != 1 {
		t.Fatalf("files = %v, err = %v", files, err)
	}
	if data, err := os.ReadFile(files[0]); err != nil || !strings.HasSuffix(string(data), "\n"+body) {
		t.Errorf("file = %q, err = %v", data, err)
	}
	for _, want := range []string{"mediumpilot started", "mediumpilot stopped", "tool failed"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("log lacks %q:\n%s", want, logs.String())
		}
	}
	if strings.Contains(logs.String(), body) {
		t.Error("log contains the draft text")
	}
}

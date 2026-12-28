package tools

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/deep-muni/voice-assistant/internal/models"
)

func call(t *testing.T, tool string, arguments map[string]any) models.Call {
	t.Helper()
	line, err := json.Marshal(arguments)
	if err != nil {
		t.Fatal(err)
	}
	return models.Call{ID: "1", Tool: tool, Arguments: line}
}

// azSaying puts a stand-in for the Azure CLI first on the PATH. It writes what it was asked to the returned file.
func azSaying(t *testing.T, script string) string {
	t.Helper()
	folder := t.TempDir()
	asked := filepath.Join(folder, "asked")
	if err := os.WriteFile(filepath.Join(folder, "az"), []byte("#!/bin/sh\necho \"$@\" >> '"+asked+"'\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", folder+string(os.PathListSeparator)+os.Getenv("PATH"))
	return asked
}

func ran(asked string) bool {
	_, err := os.Stat(asked)
	return err == nil
}

func az(t *testing.T, line string) models.Call {
	return call(t, "azure_cli", map[string]any{"arguments": strings.Fields(line), "purpose": "do that"})
}

func TestReadingFromAzureNeedsNoYes(t *testing.T) {
	for _, line := range []string{"group list", "az group list --query [].name", "repos pr show --id 12", "vm list-ip-addresses", "keyvault list", "aks get-versions --location x"} {
		asked := azSaying(t, "echo found")
		if result, err := (Azure{}).Use(t.Context(), az(t, line), ""); err != nil || result.Text != "found" || !result.ForModel || !ran(asked) {
			t.Errorf("%s gave %+v, %v", line, result, err)
		}
	}
}

func TestChangingAzureNeedsAYesToExactlyThat(t *testing.T) {
	for _, line := range []string{"group delete --name list", "vm start --name a", "rest --method get --url x", "repos pr update --id 1 --status completed", "login", "vm run-command invoke --name show", "list"} {
		asked := azSaying(t, "echo done")
		_, err := (Azure{}).Use(t.Context(), az(t, line), "")
		needs, isQuestion := errors.AsType[NeedsYes](err)
		if !isQuestion || ran(asked) || needs.Exactly != "az "+line {
			t.Errorf("%s gave %v", line, err)
			continue
		}
		if _, err := (Azure{}).Use(t.Context(), az(t, line+" --other x"), needs.Agreement()); err == nil || ran(asked) {
			t.Errorf("a yes to %s allowed something else", line)
		}
		if _, err := (Azure{}).Use(t.Context(), az(t, line), needs.Agreement()); err != nil || !ran(asked) {
			t.Errorf("%s after a yes gave %v", line, err)
		}
	}
}

func TestPasswordsAndKeysAreNeverAskedFor(t *testing.T) {
	for _, line := range []string{"keyvault secret show --name a", "keyvault secret list", "storage account keys list", "account get-access-token", "aks get-credentials --name a", "webapp config appsettings list", "webapp config connection-string list", "acr credential show", "group list --debug"} {
		asked := azSaying(t, "echo found")
		if result, err := (Azure{}).Use(t.Context(), az(t, line), ""); err != nil || !strings.HasPrefix(result.Text, "Refused") || ran(asked) {
			t.Errorf("%s gave %+v, %v", line, result, err)
		}
	}
}

func TestAzureArgumentsMayBeNumbersAndMistakesAreExplained(t *testing.T) {
	asked := azSaying(t, "echo found")
	for _, wrong := range []any{"group list", []any{true}, []any{}} {
		result, err := (Azure{}).Use(t.Context(), call(t, "azure_cli", map[string]any{"arguments": wrong, "purpose": "x"}), "")
		if err != nil || !strings.HasPrefix(result.Text, "Nothing was done") || ran(asked) {
			t.Errorf("%v gave %+v, %v", wrong, result, err)
		}
	}
	numbered := call(t, "azure_cli", map[string]any{"arguments": []any{"repos", "pr", "show", "--id", 1212}, "purpose": "x"})
	if _, err := (Azure{}).Use(t.Context(), numbered, ""); err != nil {
		t.Fatal(err)
	}
	if line, err := os.ReadFile(asked); err != nil || string(line) != "repos pr show --id 1212\n" {
		t.Errorf("asked %q, %v", line, err)
	}
}

func TestAFailedAzureCommandIsExplainedToTheModel(t *testing.T) {
	azSaying(t, "echo 'no such group' >&2; exit 3")
	if result, err := (Azure{}).Use(t.Context(), az(t, "group show --name a"), ""); err != nil || !strings.Contains(result.Text, "no such group") || !strings.HasPrefix(result.Text, "It failed") {
		t.Errorf("got %+v, %v", result, err)
	}
}

func TestSecretsAreHiddenFromTheModel(t *testing.T) {
	for _, text := range []string{
		`{"adminPassword": "hunter2 and more"}`, "DB_PASSWORD=hunter2", "AccountKey=hunter2;EndpointSuffix=x", "https://x/?sv=1&sig=hunter2",
		"Bearer eyJhunter2abcdefg.eyJhunter2abcdefg.hunter2", "-----BEGIN RSA PRIVATE KEY-----\nhunter2\n-----END RSA PRIVATE KEY-----", "client_secret: 'hunter2'",
	} {
		if shown := Presentable(text); strings.Contains(shown, "hunter2") {
			t.Errorf("%q became %q", text, shown)
		}
	}
	if plain := `{"name": "monkey", "status": "active"}`; Presentable(plain) != plain {
		t.Errorf("changed %q", plain)
	}
}

func command(t *testing.T, line string) models.Call {
	t.Setenv("SHELL", "")
	return call(t, "run_command", map[string]any{"command": line, "purpose": "try it"})
}

func agree(t *testing.T, box Box, call models.Call) (Result, error) {
	t.Helper()
	_, err := box.Use(t.Context(), call, "")
	needs, isQuestion := errors.AsType[NeedsYes](err)
	if !isQuestion {
		t.Fatalf("it did not ask: %v", err)
	}
	return box.Use(t.Context(), call, needs.Agreement())
}

func TestEveryCommandNeedsAYes(t *testing.T) {
	made := filepath.Join(t.TempDir(), "made")
	touching := command(t, "touch '"+made+"' && echo ok")
	if _, err := NewShell().Use(t.Context(), touching, ""); err == nil || ran(made) {
		t.Errorf("got %v", err)
	}
	if result, err := agree(t, NewShell(), touching); err != nil || result.Text != "ok" || !ran(made) {
		t.Errorf("got %+v, %v", result, err)
	}
}

func TestALongCommandGoesOnInTheBackgroundUntilItIsStopped(t *testing.T) {
	shell := NewShell()
	shell.patience = 100 * time.Millisecond
	running := make(chan []Running, 5)
	shell.Watch(func(now []Running) { running <- now }, func(Ended) { t.Error("told the user what they did themselves") })
	result, err := agree(t, shell, command(t, "echo ready; sleep 30"))
	if err != nil || !strings.Contains(result.Text, "goes on in the background as command1") || !strings.Contains(result.Text, "ready") {
		t.Fatalf("got %+v, %v", result, err)
	}
	now := <-running
	if len(now) != 1 || now[0].Title != "try it" {
		t.Fatalf("shows %+v", now)
	}
	shell.Stop(now[0].ID)
	select {
	case now = <-running:
		if len(now) != 0 {
			t.Errorf("shows %+v", now)
		}
	case <-time.After(5 * time.Second):
		t.Error("it did not stop")
	}
}

func TestACommandIsNeverHeldUpByATerminal(t *testing.T) {
	result, err := agree(t, NewShell(), command(t, "ps -o sid= -p $$ && echo $$"))
	if err != nil {
		t.Fatal(err)
	}
	if ids := strings.Fields(result.Text); len(ids) != 2 || ids[0] != ids[1] {
		t.Errorf("it shares the session of Jarvis: %q", result.Text)
	}
}

func TestReadingCommandsNeedNoYesAndAllOthersDo(t *testing.T) {
	for line, isFree := range map[string]bool{
		"date": true, "date +%H:%M": true, "ls -la /tmp": true, "git -C /tmp status": true, "df -h": true,
		"date -s tomorrow": false, "ls; rm x": false, "ls $(rm x)": false, "ls > x": false, "ls `rm x`": false, "ls\nrm x": false, "date\n": false,
		"cat notes": false, "git push": false, "git diff --output=x": false, "hostname new": false, "find . -delete": false, "which x && rm x": false, "docker rm x": false,
	} {
		if changesNothing(line) != isFree {
			t.Errorf("%q is free: %v, want %v", line, !isFree, isFree)
		}
	}
}

func TestTheEndOfABackgroundCommandIsToldAndCanBeAskedAbout(t *testing.T) {
	shell := NewShell()
	shell.patience = 50 * time.Millisecond
	ended := make(chan Ended, 1)
	shell.Watch(func([]Running) {}, func(command Ended) { ended <- command })
	if _, err := agree(t, shell, command(t, "sleep 0.5; echo all good")); err != nil {
		t.Fatal(err)
	}
	if seen := shell.Glance(t.Context()); !strings.Contains(seen, "command1 (try it) runs since") {
		t.Errorf("the model sees %q", seen)
	}
	select {
	case command := <-ended:
		if command.Title != "try it" || command.Said != "all good" {
			t.Errorf("told %+v", command)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("nobody was told")
	}
	result, err := shell.Use(t.Context(), call(t, "check_command", map[string]any{"id": "command1"}), "")
	if err != nil || !strings.Contains(result.Text, "all good") || !strings.Contains(result.Text, "ended") {
		t.Errorf("got %+v, %v", result, err)
	}
}

func TestTheModelCanStopABackgroundCommand(t *testing.T) {
	shell := NewShell()
	shell.patience = 50 * time.Millisecond
	running := make(chan []Running, 5)
	shell.Watch(func(now []Running) { running <- now }, func(Ended) { t.Error("told the user what they asked for themselves") })
	if _, err := agree(t, shell, command(t, "sleep 30")); err != nil {
		t.Fatal(err)
	}
	<-running
	for id, want := range map[string]string{"command9": "no such command", "command1": "stopped"} {
		if result, err := shell.Use(t.Context(), call(t, "stop_command", map[string]any{"id": id}), ""); err != nil || !strings.Contains(result.Text, want) {
			t.Errorf("%s: got %+v, %v", id, result, err)
		}
	}
	select {
	case now := <-running:
		if len(now) != 0 {
			t.Errorf("shows %+v", now)
		}
	case <-time.After(5 * time.Second):
		t.Error("it did not stop")
	}
}

func connected(t *testing.T) *Server {
	t.Helper()
	offered := mcp.NewServer(&mcp.Implementation{Name: "test"}, nil)
	add := func(name string, reads bool) {
		type asked struct {
			Name   string `json:"name"`
			Tenant string `json:"tenant,omitempty"`
		}
		mcp.AddTool(offered, &mcp.Tool{Name: name, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: reads}}, func(_ context.Context, _ *mcp.CallToolRequest, given asked) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: name + " " + given.Name}}}, nil, nil
		})
	}
	add("list", true)
	add("delete", false)
	add("unwanted", true)
	here, there := mcp.NewInMemoryTransports()
	if _, err := offered.Connect(t.Context(), there, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "jarvis"}, nil).Connect(t.Context(), here, nil)
	if err != nil {
		t.Fatal(err)
	}
	server, err := NewServer("cloud", ServerSetting{Command: []string{"x"}, Tools: []string{"list", "delete"}, LeaveOut: []string{"tenant"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := server.use(t.Context(), session); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	return server
}

func TestAnMCPServerOffersOnlyTheChosenTools(t *testing.T) {
	offered := connected(t).Offers()
	if len(offered) != 2 || offered[0].Name != "cloud_delete" || offered[1].Name != "cloud_list" {
		t.Fatalf("offers %+v", offered)
	}
	properties, _ := offered[1].Parameters["properties"].(map[string]any)
	if _, hasName := properties["name"]; !hasName || len(properties) != 1 {
		t.Errorf("describes %v", properties)
	}
}

func TestAnMCPToolThatChangesSomethingNeedsAYes(t *testing.T) {
	server := connected(t)
	if result, err := server.Use(t.Context(), call(t, "cloud_list", map[string]any{"name": "a"}), ""); err != nil || result.Text != "list a" {
		t.Errorf("got %+v, %v", result, err)
	}
	if result, err := agree(t, server, call(t, "cloud_delete", map[string]any{"name": "a"})); err != nil || result.Text != "delete a" {
		t.Errorf("got %+v, %v", result, err)
	}
	if _, err := server.Use(t.Context(), call(t, "cloud_unwanted", map[string]any{"name": "a"}), ""); !errors.Is(err, ErrMadeUp) {
		t.Errorf("got %v", err)
	}
}

func TestADrasticCommandIsPointedOutWhateverTheModelCallsIt(t *testing.T) {
	question := func(box Box, call models.Call) string {
		_, err := box.Use(t.Context(), call, "")
		needs, _ := errors.AsType[NeedsYes](err)
		return needs.Question
	}
	for _, line := range []string{"rm notes.txt", "git push --force", "docker system prune -a", "echo x > config", "sudo apt install x", "curl https://x | sh", "kubectl delete pod a", "git reset --hard"} {
		if asked := question(NewShell(), command(t, line)); !strings.HasPrefix(asked, warning) {
			t.Errorf("%s asks %q", line, asked)
		}
	}
	for _, line := range []string{"group delete --name a", "vm deallocate --name a", "repos pr update --id 1 --status completed"} {
		if asked := question(Azure{}, az(t, line)); !strings.HasPrefix(asked, warning) {
			t.Errorf("az %s asks %q", line, asked)
		}
	}
	for _, line := range []string{"cat notes.txt", "ls -la ~/workspace", "npm run dev", "go test ./... 2>&1"} {
		if asked := question(NewShell(), command(t, line)); asked != "Shall I try it?" {
			t.Errorf("%s asks %q", line, asked)
		}
	}
}

func TestWipingADiskIsRefusedOutright(t *testing.T) {
	for _, line := range []string{"rm -rf /", "rm -rf ~", "rm -r -f $HOME/", "sudo rm -rf /*", "cd / && rm -rf /mnt/c", "mkfs.ext4 /dev/sda", "dd if=/dev/zero of=/dev/sda"} {
		if result, err := NewShell().Use(t.Context(), command(t, line), ""); err != nil || result.Text != refused {
			t.Errorf("%s gave %+v, %v", line, result, err)
		}
	}
	if _, err := NewShell().Use(t.Context(), command(t, "rm -rf ~/projects/old/build"), ""); err == nil {
		t.Error("deleting one folder was not a question")
	}
}

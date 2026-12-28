package tools

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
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

// shipped is a program as the settings that come with Jarvis describe it.
func shipped(t *testing.T, name string) *CLI {
	t.Helper()
	var settings struct {
		Programs map[string]CLISetting `toml:"programs"`
	}
	if _, err := toml.DecodeFile("../../jarvis.toml", &settings); err != nil {
		t.Fatal(err)
	}
	cli, err := NewCLI(name, settings.Programs[name])
	if err != nil {
		t.Fatal(err)
	}
	return cli
}

func ran(asked string) bool {
	_, err := os.Stat(asked)
	return err == nil
}

func az(t *testing.T, line string) models.Call {
	return call(t, "run_az", map[string]any{"arguments": strings.Fields(line), "purpose": "do that"})
}

func TestReadingFromAzureNeedsNoYes(t *testing.T) {
	for _, line := range []string{"group list", "az group list --query [].name", "repos pr show --id 12", "vm list-ip-addresses", "keyvault list", "aks get-versions --location x"} {
		asked := azSaying(t, "echo found")
		if result, err := shipped(t, "az").Use(t.Context(), az(t, line), ""); err != nil || result.Text != "found" || !result.ForModel || !ran(asked) {
			t.Errorf("%s gave %+v, %v", line, result, err)
		}
	}
}

func TestChangingAzureNeedsAYesToExactlyThat(t *testing.T) {
	for _, line := range []string{"group delete --name list", "vm start --name a", "rest --method get --url x", "repos pr update --id 1 --status completed", "login", "vm run-command invoke --name show", "list", "vm show-it delete", "--name x group list"} {
		asked := azSaying(t, "echo done")
		_, err := shipped(t, "az").Use(t.Context(), az(t, line), "")
		needs, isQuestion := errors.AsType[NeedsYes](err)
		if !isQuestion || ran(asked) || needs.Exactly != "az "+line {
			t.Errorf("%s gave %v", line, err)
			continue
		}
		if _, err := shipped(t, "az").Use(t.Context(), az(t, line+" --other x"), needs.Agreement()); err == nil || ran(asked) {
			t.Errorf("a yes to %s allowed something else", line)
		}
		if _, err := shipped(t, "az").Use(t.Context(), az(t, line), needs.Agreement()); err != nil || !ran(asked) {
			t.Errorf("%s after a yes gave %v", line, err)
		}
	}
}

func TestPasswordsAndKeysAreNeverAskedFor(t *testing.T) {
	for _, line := range []string{"keyvault secret show --name a", "keyvault secret list", "storage account keys list", "account get-access-token", "aks get-credentials --name a", "webapp config appsettings list", "webapp config connection-string list", "acr credential show", "group list --debug", "group list --debug=true", "KeyVault Secret show", "keyvault certificate show --name a", "network vnet-gateway list-keys"} {
		asked := azSaying(t, "echo found")
		if result, err := shipped(t, "az").Use(t.Context(), az(t, line), ""); err != nil || !strings.HasPrefix(result.Text, "Refused") || ran(asked) {
			t.Errorf("%s gave %+v, %v", line, result, err)
		}
	}
}

func TestAzureArgumentsMayBeNumbersAndMistakesAreExplained(t *testing.T) {
	asked := azSaying(t, "echo found")
	for _, wrong := range []any{"group list", []any{true}, []any{}} {
		result, err := shipped(t, "az").Use(t.Context(), call(t, "run_az", map[string]any{"arguments": wrong, "purpose": "x"}), "")
		if err != nil || !strings.HasPrefix(result.Text, "Nothing was done") || ran(asked) {
			t.Errorf("%v gave %+v, %v", wrong, result, err)
		}
	}
	numbered := call(t, "run_az", map[string]any{"arguments": []any{"repos", "pr", "show", "--id", 1212}, "purpose": "x"})
	if _, err := shipped(t, "az").Use(t.Context(), numbered, ""); err != nil {
		t.Fatal(err)
	}
	if line, err := os.ReadFile(asked); err != nil || string(line) != "repos pr show --id 1212\n" {
		t.Errorf("asked %q, %v", line, err)
	}
}

func TestAFailedAzureCommandIsExplainedToTheModel(t *testing.T) {
	azSaying(t, "echo 'no such group' >&2; exit 3")
	if result, err := shipped(t, "az").Use(t.Context(), az(t, "group show --name a"), ""); err != nil || !strings.Contains(result.Text, "no such group") || !strings.HasPrefix(result.Text, "It failed") {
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
	if _, err := NewShell(nil).Use(t.Context(), touching, ""); err == nil || ran(made) {
		t.Errorf("got %v", err)
	}
	if result, err := agree(t, NewShell(nil), touching); err != nil || result.Text != "ok" || !ran(made) {
		t.Errorf("got %+v, %v", result, err)
	}
}

func TestACommandIsNeverHeldUpByATerminal(t *testing.T) {
	result, err := agree(t, NewShell(nil), command(t, "ps -o sid= -p $$ && echo $$"))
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
		"git push": false, "git diff --output=x": false, "hostname new": false, "find . -delete": false, "which x && rm x": false, "docker rm x": false,
		"alias | grep -i server": true, "find ~ -maxdepth 5 -iname 'my project' -not -path '*/node_modules/*' 2>/dev/null | head -20": true,
		"ls ~/work && git -C ~/work log --oneline -5": true, `ps aux | grep "node" | wc -l`: true, "git log --since='7 days ago'": true,
		"alias x='rm y'": false, "find . -name x -exec rm {} +": false, "find . '-del'ete": false, "find . -fprintf x y": false, "alias | tee x": false,
		"ls | xargs rm": false, "ls | grep x ~/.netrc": false, "ls | grep -f ~/.netrc": false, "ls | sort -o x": false, "ls | uniq - x": false,
		"ls & rm x": false, "ls 2>/dev/nullx": false, "ls 2>x": false, "ls || rm x": false, `ls "$(rm x)"`: false, `ls "a`: false, "git log --output=x": false,
		"git branch new": false, "git log --since=x --output=y": false, "grep x ~/.netrc": false, "cat notes": true, "cat notes || echo none": true, "echo hi > notes": false, "echo $(id)": false, "cd ~/work && sed -n '10,40p' src/main.go": true, `grep -rn --include="*.go" "func main" src | head -5`: true,
		"tail -n 50 build/x.log": true, "git diff main -- src/a.go": true, "git show HEAD~1": true, "wc -l a b": true,
		"cat .env": false, "cat ~/.ssh/config": false, "cd ~/.ssh && cat config": false, "cat ~/.s*h/config": false, "cat *": false, "cat /proc/self/environ": false,
		"git show HEAD:.env.local": false, "grep -r x ~/.aws": false, "sed -i s/a/b/ x": false, "sed -n '1w x' y": false, "sed -n 1p": false, "tail -f x": false,
		"git diff --ext-diff": false, "grep -f x y": false, "cat": false, "cat x > y": false, "cat x | sh": false, "du --files0-from=x": false, "": false, "ls |": false,
	} {
		if changesNothing(line) != isFree {
			t.Errorf("%q is free: %v, want %v", line, !isFree, isFree)
		}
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
		if asked := question(NewShell(nil), command(t, line)); !strings.HasPrefix(asked, warning) {
			t.Errorf("%s asks %q", line, asked)
		}
	}
	for _, line := range []string{"group delete --name a", "vm deallocate --name a", "repos pr update --id 1 --status completed"} {
		if asked := question(shipped(t, "az"), az(t, line)); !strings.HasPrefix(asked, warning) {
			t.Errorf("az %s asks %q", line, asked)
		}
	}
	for _, line := range []string{"cat .env", "touch ~/workspace", "npm run dev", "go test ./... 2>&1"} {
		if asked := question(NewShell(nil), command(t, line)); asked != "Shall I try it?" {
			t.Errorf("%s asks %q", line, asked)
		}
	}
}

func TestWipingADiskIsRefusedOutright(t *testing.T) {
	for _, line := range []string{"rm -rf /", "rm -rf ~", "rm -r -f $HOME/", "sudo rm -rf /*", "cd / && rm -rf /mnt/c", "mkfs.ext4 /dev/sda", "dd if=/dev/zero of=/dev/sda"} {
		if result, err := NewShell(nil).Use(t.Context(), command(t, line), ""); err != nil || result.Text != refused {
			t.Errorf("%s gave %+v, %v", line, result, err)
		}
	}
	if _, err := NewShell(nil).Use(t.Context(), command(t, "rm -rf ~/projects/old/build"), ""); err == nil {
		t.Error("deleting one folder was not a question")
	}
}

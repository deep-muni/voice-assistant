package programs

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/deep-muni/voice-assistant/internal/core/models"
	"github.com/deep-muni/voice-assistant/internal/core/tools"
	"github.com/deep-muni/voice-assistant/internal/core/tools/toolstest"
)

// decides tells what happens to a command line: it runs, it asks first, or it is refused.
func decides(cli *CLI, line string) string {
	arguments := strings.Fields(line)
	switch {
	case cli.refuses(arguments):
		return "refused"
	case cli.onlyReads(arguments):
		return "runs"
	default:
		return "asks"
	}
}

func TestAnyProgramIsUsedByItsDescriptionAlone(t *testing.T) {
	kubectl, err := NewCLI("kubectl", CLISetting{Reads: []string{"get *", "version"}, Never: []string{"*secret*", "config view", "--token"}})
	if err != nil {
		t.Fatal(err)
	}
	for line, want := range map[string]string{
		"get pods": "runs", "get pods -n shop": "runs", "version": "runs",
		"get": "asks", "delete pod a": "asks", "forget pods": "asks", "-n shop get pods": "asks",
		"get secret a": "refused", "get pods,secrets": "refused", "config view": "refused", "get pods --token=x": "refused",
	} {
		if got := decides(kubectl, line); got != want {
			t.Errorf("%s: %s, want %s", line, got, want)
		}
	}
	if kubectl.onlyReads([]string{"delete", "x get pods"}) || kubectl.onlyReads([]string{"get", "pods\ndelete"}) {
		t.Error("an argument with spaces passed for reading")
	}
}

func TestGitHubIsReadFreelyAndChangedOnlyAfterAYes(t *testing.T) {
	gh := shipped(t, "gh")
	for line, want := range map[string]string{
		"pr list": "runs", "pr view 12 --comments": "runs", "pr checkout 12": "runs", "repo clone a/b": "runs", "pr diff 12": "runs", "issue view 3": "runs", "search prs --author x": "runs",
		"pr merge 12": "asks", "pr review 12 --approve": "asks", "issue comment 3 --body x": "asks", "api repos/a/b": "runs", "api repos/a/b --jq .name": "runs", "api repos/a/b -X GET": "runs",
		"api repos/a/b -X DELETE": "asks", "api repos/a/b -XDELETE": "asks", "api repos/a/b --method=PATCH": "asks", "api repos/a/b -f x=y": "asks", "api repos/a/b -X GET --method POST": "asks", "api graphql -f query=x": "asks", "repo delete a": "asks",
		"auth token": "refused", "secret list": "refused", "variable list": "refused", "ssh-key list": "refused",
	} {
		if got := decides(gh, line); got != want {
			t.Errorf("gh %s: %s, want %s", line, got, want)
		}
	}
}

func TestAProgramIsOfferedOnlyWhenItIsInstalled(t *testing.T) {
	folder := t.TempDir()
	t.Setenv("PATH", folder)
	cli, err := NewCLI("weather", CLISetting{About: "For the weather."})
	if err != nil {
		t.Fatal(err)
	}
	if offers := cli.Offers(); len(offers) > 0 {
		t.Errorf("offers %+v", offers)
	}
	if err := os.WriteFile(filepath.Join(folder, "weather"), []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if offers := cli.Offers(); len(offers) != 1 || offers[0].Name != "run_weather" || !strings.Contains(offers[0].Description, "For the weather.") {
		t.Errorf("offers %+v", offers)
	}
}

func TestAProgramGetsItsOwnEnvironment(t *testing.T) {
	cli, err := NewCLI("shell", CLISetting{Program: "sh", Environment: map[string]string{"GREETING": "hello"}})
	if err != nil {
		t.Fatal(err)
	}
	result, err := toolstest.Agree(t, cli, toolstest.Call(t, "run_shell", map[string]any{"arguments": []string{"-c", "echo $GREETING"}, "purpose": "greet"}))
	if err != nil || result.Text != "hello" {
		t.Errorf("got %+v, %v", result, err)
	}
}

func TestADescriptionWithAnImpossibleNameIsAMistakeInTheSettings(t *testing.T) {
	names := []string{"", "my tool", "a;b"}
	if slices.ContainsFunc(names, func(name string) bool {
		_, err := NewCLI(name, CLISetting{})
		return errors.Unwrap(err) != nil || err == nil
	}) {
		t.Error("a wrong name was accepted")
	}
}

func TestAnyPartOfAzureDevOpsIsReadFreely(t *testing.T) {
	az := shipped(t, "az")
	reading := "devops invoke --area git --resource items --route-parameters project=a repositoryId=b --org https://dev.azure.com/a"
	for line, want := range map[string]string{
		reading: "runs", reading + " --http-method GET -o json": "runs",
		reading + " --http-method POST": "asks", reading + " --http-method=DELETE": "asks", reading + " --in-file x": "asks", reading + " --out-file x": "asks",
		"devops invoke --area git --org https://example.com": "asks", reading + " --http POST": "asks", "rest --url https://example.com": "asks",
	} {
		if got := decides(az, line); got != want {
			t.Errorf("az %s: %s, want %s", line, got, want)
		}
	}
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
	if _, err := toml.DecodeFile("../../../jarvis.toml", &settings); err != nil {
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
	return toolstest.Call(t, "run_az", map[string]any{"arguments": strings.Fields(line), "purpose": "do that"})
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
		needs, isQuestion := errors.AsType[tools.NeedsYes](err)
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
		result, err := shipped(t, "az").Use(t.Context(), toolstest.Call(t, "run_az", map[string]any{"arguments": wrong, "purpose": "x"}), "")
		if err != nil || !strings.HasPrefix(result.Text, "Nothing was done") || ran(asked) {
			t.Errorf("%v gave %+v, %v", wrong, result, err)
		}
	}
	numbered := toolstest.Call(t, "run_az", map[string]any{"arguments": []any{"repos", "pr", "show", "--id", 1212}, "purpose": "x"})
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

func TestADrasticUseOfAProgramIsPointedOutWhateverTheModelCallsIt(t *testing.T) {
	for _, line := range []string{"group delete --name a", "vm deallocate --name a", "repos pr update --id 1 --status completed"} {
		_, err := shipped(t, "az").Use(t.Context(), az(t, line), "")
		if needs, _ := errors.AsType[tools.NeedsYes](err); !strings.HasPrefix(needs.Question, tools.Warning) {
			t.Errorf("az %s asks %q", line, needs.Question)
		}
	}
}

func TestAProgramKeepsToWhatEveryToolDoes(t *testing.T) {
	azSaying(t, "echo found")
	toolstest.Check(t, shipped(t, "az"))
}

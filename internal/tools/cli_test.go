package tools

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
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
		"pr list": "runs", "pr view 12 --comments": "runs", "pr diff 12": "runs", "issue view 3": "runs", "search prs --author x": "runs",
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
	result, err := agree(t, cli, call(t, "run_shell", map[string]any{"arguments": []string{"-c", "echo $GREETING"}, "purpose": "greet"}))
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

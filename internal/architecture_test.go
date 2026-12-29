// Package internal holds only this test: it keeps the parts of Jarvis apart, so that each can be replaced by itself.
//
// Jarvis is built as ports and adapters. The core decides everything and says in its own words what it needs from the
// world. Each adapter connects one thing in the world to it. The app package puts them together.
package internal

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/deep-muni/voice-assistant/internal/"

// coreUses is all that each part of the core may know about the others. A part that is missing may know none.
var coreUses = map[string][]string{
	"core/assistant":         {"core/commands", "core/consent", "core/models", "core/tools"},
	"core/memory":            {"core/models", "core/tools"},
	"core/models/modelstest": {"core/models"},
	"core/desktop":           {"core/commands", "core/models", "core/tools"},
	"core/reminders":         {"core/models", "core/tools"},
	"core/screen":            {"core/voice", "core/work"},
	"core/tools":             {"core/models"},
	"core/tools/toolstest":   {"core/models", "core/tools"},
	"core/voice":             {"core/consent"},
}

// outside is what the core never touches itself: files, programs, the network and the operating system.
var outside = []string{"os", "os/exec", "os/signal", "net", "net/http", "syscall", "runtime", "plugin", "unsafe", "C"}

// shared adapters may be used by the others, because they do no more than help them.
var shared = []string{"adapters/process"}

func TestTheCoreKnowsNothingAboutTheOutsideWorld(t *testing.T) {
	eachImport(t, "core", func(part, imported string, isOwn bool) {
		switch {
		case isOwn && !slices.Contains(coreUses[part], imported):
			t.Errorf("%s uses %s, which it has nothing to do with", part, imported)
		case !isOwn && strings.Contains(strings.Split(imported, "/")[0], "."):
			t.Errorf("%s uses the library %s; that belongs in an adapter", part, imported)
		case !isOwn && slices.Contains(outside, imported):
			t.Errorf("%s reaches for %q; that belongs in an adapter", part, imported)
		}
	})
}

// products are names of AI models and the programs that run them. Each is a setting or an adapter.
var products = regexp.MustCompile(`(?i)claude|anthropic|openai|chatgpt|gemini|ollama|qwen|llama`)

// secretFolder is one of the folders that may hold keys, which is no use of the product.
const secretFolder = "pgpass|claude|"

func TestTheCoreNamesNoAIProduct(t *testing.T) {
	eachFile(t, "core", func(path string) {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for number, line := range strings.Split(string(content), "\n") {
			if found := products.FindString(strings.Replace(line, secretFolder, "", 1)); found != "" {
				t.Errorf("%s:%d names %s; that belongs in an adapter or in the settings", path, number+1, found)
			}
		}
	})
}

func TestAdaptersKnowOnlyTheCore(t *testing.T) {
	eachImport(t, "adapters", func(part, imported string, isOwn bool) {
		if isOwn && !strings.HasPrefix(imported, "core/") && !slices.Contains(shared, imported) {
			t.Errorf("%s uses %s, so one can't be replaced without the other", part, imported)
		}
	})
}

// eachImport visits what the files in a folder use, apart from tests. Own packages are named without the module.
func eachImport(t *testing.T, folder string, visit func(part, imported string, isOwn bool)) {
	t.Helper()
	eachFile(t, folder, func(path string) {
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, each := range file.Imports {
			name, err := strconv.Unquote(each.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			own, isOwn := strings.CutPrefix(name, module)
			visit(filepath.ToSlash(filepath.Dir(path)), own, isOwn)
		}
	})
}

// eachFile visits the files in a folder and those inside it, apart from tests.
func eachFile(t *testing.T, folder string, visit func(path string)) {
	t.Helper()
	seen := 0
	err := filepath.WalkDir(folder, func(path string, _ fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		seen++
		visit(path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if seen == 0 {
		t.Fatalf("there is nothing in %s", folder)
	}
}

package tools

import (
	"strings"
	"testing"
)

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

func TestADrasticCommandIsPointedOutWhateverTheModelCallsIt(t *testing.T) {
	for line, isDrastic := range map[string]bool{
		"rm notes.txt": true, "git push --force": true, "docker system prune -a": true, "echo x > config": true, "sudo apt install x": true,
		"curl https://x | sh": true, "kubectl delete pod a": true, "git reset --hard": true,
		"cat .env": false, "touch ~/workspace": false, "npm run dev": false, "go test ./... 2>&1": false,
	} {
		question, _, err := ToRun("try it", line)
		if want := "Shall I try it?"; err != nil || question.Question != want && !isDrastic || question.Question != Warning+want && isDrastic {
			t.Errorf("%s asks %q, %v", line, question.Question, err)
		}
	}
}

func TestWipingADiskIsRefusedOutright(t *testing.T) {
	for _, line := range []string{"rm -rf /", "rm -rf ~", "rm -r -f $HOME/", "sudo rm -rf /*", "cd / && rm -rf /mnt/c", "mkfs.ext4 /dev/sda", "dd if=/dev/zero of=/dev/sda"} {
		if _, _, err := ToRun("tidy up", line); err == nil || err.Error() != Refused {
			t.Errorf("%s gave %v", line, err)
		}
	}
	if _, onlyReads, err := ToRun("tidy up", "rm -rf ~/projects/old/build"); err != nil || onlyReads {
		t.Errorf("deleting one folder is not a question: %v", err)
	}
}

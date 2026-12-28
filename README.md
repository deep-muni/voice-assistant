# Jarvis

A hands-free voice assistant for Windows with WSL. Say "Jarvis", then just talk. Small talk is answered at once; real work goes to hidden Claude Code sessions, and Jarvis tells you the outcome.

- **Hearing** runs on the laptop. No recording leaves it.
- **Speaking** uses an online British voice and falls back to one on the laptop. `prefer_online_voice = false` keeps replies on the laptop too.
- **Nothing others can see happens without a clear yes**: posting, approving, pushing, deleting.

## Set up

Needs WSL2 with systemd, [uv](https://docs.astral.sh/uv/), Claude Code, `parecord` (package `pulseaudio-utils`), and the Azure CLI with its `azure-devops` extension.

```sh
bin/setup        # packages, about 700 MB of speech models, the command and the service
jarvis start
```

Put your own folders, Azure organisation and server commands in `config.local.toml`, which git ignores; `config.toml` shows what it can hold.

## Use

| Say | What happens |
|---|---|
| "Jarvis, review PR 6312" | Reviews it in a hidden session and tells you the counts |
| "Explain finding 4" | Asks the session that did the review |
| "Post only 1 and 3" / "Approve it with suggestions" | After your yes, in your name |
| "What's waiting for my review?" | Reads the list from Azure |
| "Start my servers" | Opens them in tabs |
| "Open YouTube and search for space documentaries" | Opens the page |
| Anything else that needs work | A Claude session does it |
| "Stand by" / "Stop listening" | Waits for its name / switches off |

`jarvis log` follows what it hears and says. `jarvis stop` switches it off. `jarvis --help` lists the rest.
When it stops by itself, for example because the laptop slept, it starts again and notes the reason in `~/.local/state/jarvis/jarvis.log`.

The popup's buttons: blue microphone to talk, purple microphone to interrupt, ■ to stand by, ✕ to switch off.

## How it is built

One process with ports and adapters. Dependencies point inward, and `tests/test_architecture.py` keeps it that way.

| Part | Holds |
|---|---|
| `jarvis/core` | The conversation and its rules. No Windows, sound, Azure or Claude |
| `jarvis/audio`, `jarvis/screen` | Microphone, speech models, voices; popup and live log |
| `jarvis/claude` | The conversation with Claude, hidden sessions and their approvals |
| `jarvis/desks`, `jarvis/reviews` | One `Desk` for each area of work |
| `jarvis/azure.py`, `jarvis/windows.py` | Azure DevOps; PowerShell and Windows Terminal |
| `jarvis/app.py` | Puts it all together |

**To add an ability**, write a `Desk` (see `jarvis/core/work.py`), explain its markers in `instructions`, and add it to the `FrontDesk` in `jarvis/app.py`. Return an errand for work that needs no yes, and a proposal for work that does.

## The new Jarvis

It is being rebuilt so that it runs without Claude Code, with any AI model or none, and later on Windows without WSL, Linux and macOS. The Python version above stays until the new one can replace it.

```sh
bin/setup                                                  # speech models; skip it if you already ran it
bin/build                                                  # needs Go, a C compiler and the .NET SDK (10 or newer)
bin/background on                                          # start with Windows, and now
build/jarvis/jarvis "open notepad and put it on the left"  # one request
build/jarvis/jarvis                                        # keep typing requests here
build/jarvis/jarvis -test-models                           # try the AI models in jarvis.toml
```

What it can do: open apps and websites; search the websites in `jarvis.toml`, also for the weather and news; bring forward, arrange, minimise and maximise windows; switch desktops; change the volume; tell the time and date. Anything else needs an AI model.

**The AI models** are tried in the order set under `[jobs]` in `jarvis.toml`; the next one answers when one can't.

- `claude` asks [Claude Code](https://code.claude.com/docs/en/overview), when it is installed and signed in. Jarvis never sees the sign-in, and Claude Code gets no tools, so it can only answer. What you ask and the conversation so far go to Anthropic and count towards your plan.
- `laptop` runs on this computer in Docker, without an account. Nothing leaves the computer, and it also works offline.

To keep everything on this computer, set `conversation = ["laptop"]`. The laptop model takes about 2 GB of memory. To set it up once:

```sh
docker compose up -d                                      # start it now, and whenever Docker starts
docker compose exec models ollama pull qwen3:1.7b         # download the model, 1.4 GB
```

If the download hardly moves, run the pull once with the computer's own network instead:

```sh
docker run -d --rm --name jarvis-download --network host -e OLLAMA_HOST=127.0.0.1:11435 -v jarvis_models:/root/.ollama ollama/ollama:0.40.26
docker exec jarvis-download ollama pull qwen3:1.7b && docker stop jarvis-download
```

It usually replies in 2 to 3 seconds, and the first time later. It is a small model: it sometimes picks the wrong action or gets a fact wrong.

`docker compose down` stops it, and `docker compose down --volumes` also deletes the model. `jarvis.toml` sets which model is used, and can name others, also online ones.

- **The window** shows what Jarvis hears and does. When idle it is only the orb; point at it to type. The orb's colour shows what it is doing: green while it listens, yellow while it thinks, blue while it speaks, purple while it waits for your yes, red when something failed, and grey on standby. Drag the orb to any place on any screen, and it stays there; the arrow keys move it too. Press the orb to talk without its name, Stop to end what it is doing, and the number beside the orb, which appears only while there is work, for the list of what is being done and what waits. It needs Microsoft's WebView2, which comes with Windows 11.
- **Talking**: say “Jarvis” and what you want. After an answer you have a few seconds to go on without the name; otherwise it reacts to nothing but its name. Talk over it to interrupt it, and say “stop”, “bye bye” or “stand by” to end the conversation. `calls_you` in `jarvis.toml` sets how it addresses you.
- **In the background**: `bin/background on` starts Jarvis whenever you sign in to Windows, without a terminal, and again if it fails. The ✕ in the window closes it until you next sign in. `bin/background start` opens it again, `off` stops it from starting by itself, `status` tells how it stands. It never listens without its window.
- **Privacy**: hearing runs on this computer. What Jarvis says is sent to Microsoft to be read aloud; empty `online` in `jarvis.toml` to use the voice on this computer instead. Speech that is not meant for Jarvis is not shown or kept, and it does not listen while another app uses the microphone. Requests go to an AI model only when their wording is not enough, and only to the one in your settings.
- **Your own programs**: Jarvis uses any command-line program you describe under `[programs.NAME]` in `jarvis.toml`: what it is for, which of its commands only read, and which are never allowed. The Azure CLI and GitHub CLI are described there already; one that isn't installed is left out by itself. Jarvis also runs commands and scripts in your shell, and uses any MCP server named under `[mcp.NAME]`. None of this needs new code. What takes longer than 15 seconds goes on in the background.
- **Claude Code** (if you have it): "do a review of pull request 12" or "fix the failing test" starts a Claude Code session in the background, after your yes, in a project you trusted in Claude Code. Jarvis itself runs without it; `claude_code` under `[tools]` turns it off.
- **Background work**: the number beside the orb opens the list of what goes on in the background. Press an entry to see it in a terminal (for Claude Code, that is the session itself, where you can take over) or its square to stop it. You can also ask: "how is the review going?", "open it", "stop everything". Jarvis tells you when something ends or waits for you.
- **Videos and music**: what your own speakers play is not taken for you, even when somebody in a video says “Jarvis”. Windows tells Jarvis what was played in the last half minute; it is kept in memory only, turned into words on this computer, and compared with what the microphone heard. You can talk over a video. While something plays, Jarvis finishes its sentence instead of stopping when it hears a voice; press Stop to end it.
- **Your yes**: looking something up, reading files and reading through your programs need no permission; looking into files that usually hold passwords or keys does. Everything else, such as most commands, a Claude Code task or a change through one of your programs, is shown exactly first and only happens after you say “yes” or press Yes; no answer in 45 seconds means no. Jarvis itself warns when a command looks drastic, such as deleting, stopping, pushing or deploying, and refuses to wipe a disk or a whole home or system folder. Passwords, keys and tokens are never asked for, and hidden when they turn up in an answer.
- **Your own settings**: put names of organisations and projects in `jarvis.local.toml` beside `jarvis.toml`, under `notes`. Git ignores that file. Run `bin/build` after a change.
- **Working in apps**: Jarvis can read an open window, click, type, press keys, scroll and draw, so "what does this page say?", "draw a house in Paint" or "type npm test in the terminal" need no code of their own. It reads through the interface Windows has for screen readers and sends what it read to the AI model with passwords, keys and card numbers hidden. Where words are not enough, such as for a drawing, it looks at a picture of that one window with the same things blacked out, and keeps none. It asks before it sends, deletes, pays or confirms something, never types passwords, and never looks into the apps in `never_look_into`. In a terminal, a line that only looks something up runs at once, and every other line runs after your yes. `hands = false` turns all of this off.
- **Words on the screen**: the orb tells by its colour what goes on. Words appear when Jarvis needs your yes or when you typed; `show_words = true` shows them always.
- **Log**: `build/jarvis/jarvis.log` holds what you asked, what Jarvis answered, how long it took, and every failure or crash. It stays on this computer, and only you can read it. When Jarvis starts and it is over 5 MB, a new one begins and one old one is kept. Set `log_words = false` in `jarvis.toml` to leave the words out. To follow it: `tail -f build/jarvis/jarvis.log`.
- **No exe is added to Windows**: Microsoft's own `dotnet` runs a small package from this folder. WebView2 keeps its files in `%LOCALAPPDATA%\VoiceAssistant`.

### How it is built

Jarvis is built as ports and adapters (hexagonal architecture). The core decides everything, and says in its own words what it needs from the world: these are the ports. An adapter connects one thing in the world to such a port, so each can be replaced or added by itself. `internal/architecture_test.go` fails as soon as a part uses something it should not know.

| Core (`internal/core`) | Decides | Its ports |
|---|---|---|
| `commands` | What an everyday request means, by its wording alone | |
| `assistant` | Plain commands first, then the AI model, one step at a time | `Doer` |
| `models` | What an AI model is asked and answers | `Model` |
| `tools` | What needs a yes, what only reads, what is hidden, and what goes on in the background | `Box`, `Job` |
| `desktop` | How apps and windows are found and used, and what needs a yes there | `System`, `Screen` |
| `voice` | The spoken conversation: its name, follow-ups, calls | `Ears`, `Mouth`, `Speakers` |
| `screen`, `work`, `consent` | What the window shows, the work list, and a yes from a no | |

| Adapter (`internal/adapters`) | Connects |
|---|---|
| `llm` | AI models, replaceable in the settings |
| `programs`, `claudecode`, `mcpserver` | Commands and programs described in the settings, Claude Code, MCP servers |
| `helper`, `window` | The desktop helper and the window, one line of JSON at a time |
| `speech`, `sound` | Speech models; microphone and speakers |
| `platform` | What differs between operating systems |
| `process` | Runs programs, for the other adapters |

`internal/app` puts it all together with the settings from `jarvis.toml`. Names of apps, websites, models and programs are settings, never code. `platform/windows` holds the helper and the window for Windows, in C#, and `ui` the page in the window (`ui/preview.html` shows every state through a local web server). `jarvis/audio/online_voice_server.py` reaches the online voice and is shared with the Python version.

**To add something**, no other part has to change:

| To add | Do this | What tests it |
|---|---|---|
| An AI model, website, program or MCP server | Name it in `jarvis.toml` | `jarvis -test-models` for models |
| Another kind of connection to AI models | A `Model` in `adapters/llm`, listed in `connections` | `core/models/modelstest`, the same for each kind |
| Another ability | A `tools.Box` in its own adapter, added in `app/toolkit.go` | `core/tools/toolstest`, the same for each box |
| Another operating system | Its entry in `adapters/platform`, and a desktop helper that speaks the messages in `platform/protocol.json` | Those examples, which both sides are tested against |

### Where it runs

| System | Typing, AI models, programs | Screen, window and voice |
|---|---|---|
| Windows with WSL | Yes | Yes |
| Windows alone | Compiles, except sound and speech; never tried | The helper is the same, but nothing builds it there yet |
| Linux, macOS | Linux: tested without a screen. macOS: compiles, except sound and speech; never tried | Not yet: they need a desktop helper |

Without a desktop helper Jarvis still starts, and says so when something needs the screen.

## Check

```sh
bin/check                               # format, lint, tests, coverage, other systems and the Windows part; also on GitHub for every push
.venv/bin/python checks/hearing.py      # hearing, with generated voices; takes minutes
```

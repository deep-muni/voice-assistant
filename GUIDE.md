# Setting up Jarvis, and how it works

What Jarvis can do for you is in the [README](README.md). This page is for whoever installs it, changes its settings or works on it.

## Set up

```sh
bin/setup                                                  # about 700 MB of speech models, and the online voice (needs uv)
bin/build                                                  # needs Go, a C compiler and, in WSL, the .NET SDK (10 or newer)
bin/background on                                          # start with Windows, and now
build/jarvis/jarvis "open notepad and put it on the left"  # one request
build/jarvis/jarvis                                        # keep typing requests here
build/jarvis/jarvis -test-models                           # try the AI models in jarvis.toml
```

What it can do: open apps and websites; search the websites in `jarvis.toml`, also for the weather and news; bring forward, arrange, minimise and maximise windows; switch desktops; change the volume; pause, go on with and skip music and videos; tell the time and date; set timers and reminders. Anything else needs an AI model.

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
- **In the background**: `bin/background on` starts Jarvis whenever you sign in to Windows, without a terminal, and again if it fails. The ✕ in the window closes it until you next sign in. `bin/background start` opens it again, `off` stops it from starting by itself, `status` tells how it stands. `shortcut` puts Jarvis on the Windows desktop and in the Start menu, and lets you start it by typing `jarvis` into Win + R; `no-shortcut` takes that away again. It never listens without its window.
- **On Linux and macOS**: `bin/background shortcut` puts Jarvis in the menu with your apps, or on the desktop of a Mac. There it has no window yet, so it opens in a terminal, where you type to it. Windows without WSL has no way to start it yet.
- **Moving its folder**: the shortcuts, and starting at sign-in, find Jarvis again by themselves when its folder is moved or renamed within your home folder. The first start after that can take a minute longer. After a move to anywhere else, or if you made them with an older version, run `bin/background shortcut` and `on` once more.
- **Privacy**: hearing runs on this computer. What Jarvis says is sent to Microsoft to be read aloud; empty `online` in `jarvis.toml` to use the voice on this computer instead. The online voice is the one of the Edge browser and not meant for other programs, so Microsoft can shut it out at any time; Jarvis then goes on with the voice on this computer. Speech that is not meant for Jarvis is not shown or kept, and it does not listen while another app uses the microphone. Requests go to an AI model only when their wording is not enough, and only to the one in your settings.
- **Your own programs**: Jarvis uses any command-line program you describe under `[programs.NAME]` in `jarvis.toml`: what it is for, which of its commands only read, and which are never allowed. The Azure CLI and GitHub CLI are described there already; one that isn't installed is left out by itself. Jarvis also runs commands and scripts in your shell, and uses any MCP server named under `[mcp.NAME]`. None of this needs new code. What takes longer than 15 seconds goes on in the background.
- **Claude Code** (if you have it): "do a review of pull request 12" or "fix the failing test" starts a Claude Code session in the background, in a project you trusted in Claude Code. Jarvis itself runs without it; `claude_code` under `[tools]` turns it off.
- **Background work**: the number beside the orb opens the list of what goes on in the background. Press an entry to see it in a terminal (for Claude Code, that is the session itself, where you can take over) or its square to stop it. You can also ask: "how is the review going?", "open it", "stop everything". Jarvis tells you when something ends or waits for you.
- **Videos and music**: "pause the music", "resume" and "next song" work for whatever plays, in an app or on a website, as the media keys do. What your own speakers play is not taken for you, even when somebody in a video says “Jarvis”. Windows tells Jarvis what was played in the last half minute; it is kept in memory only, turned into words on this computer, and compared with what the microphone heard. You can talk over a video. While something plays, Jarvis finishes its sentence instead of stopping when it hears a voice; press Stop to end it.
- **Your yes**: small and ordinary things simply happen: looking something up, running commands, renaming, saving, working in apps, a coding task for Claude Code. Jarvis asks once before it deletes, stops, installs or overwrites something, before it reaches others (sending, posting, pushing, a web address in a command, a change through a program with your account), before it looks into files that usually hold passwords or keys, before it opens the page of a stranger once it has read something, so that nothing it read can be sent away in an address, and when it can't tell what a command or button does. Websites in your settings or `notes`, those you name yourself and the first link it finds in what it read open at once. It then shows exactly what will happen, and only does it after you say “yes” or press Yes, also when you asked for it yourself; no answer in 45 seconds means no. When an app asks once more about the same thing, Jarvis answers it. It goes by the words of a command, so it can't know what a script of yours does inside. Jarvis itself warns when a command looks drastic, such as deleting, stopping, pushing or deploying, and refuses to wipe a disk or a whole home or system folder. Passwords, keys and tokens are never asked for, and hidden when they turn up in an answer.
- **Your own settings**: put names of organisations and projects in `jarvis.local.toml` beside `jarvis.toml`, under `notes`. Git ignores that file. Run `bin/build` after a change.
- **What it remembers**: say "remember that the dashboard is Grafana", "never open links in Edge" or "forget that", and Jarvis keeps to it from then on, also after a restart. It also keeps the commands that worked in your shell or in a terminal it opened for you, so that it need not look for them the next time. How a line went that it typed into a terminal that was already open can't be known, so that one only counts once it was used twice. All of it is in `~/.config/jarvis/memory.toml` (on a Mac in `~/Library/Application Support/jarvis`), which you can read and change at any time. It holds up to 50 notes and 50 commands, and your notes and the 10 commands used most go to the AI model with your requests. Passwords and keys that Jarvis recognises are not kept. The AI model follows your notes, but they are no lock: what needs your yes stays the same whatever they say. Once Jarvis has read something for a request, it asks before it remembers or forgets, so that no page can tell it what to do from then on. `memory = false` turns this off.
- **Timers and reminders**: "set a timer for 10 minutes", "remind me at 5 pm to call Mom" or "wake me up at 7 am" work at once, without the AI model; it understands freer wordings, such as "remind me tomorrow morning". Each shows in the list beside the orb until it is due, where its square cancels it; "cancel the timer" works too. Jarvis has to be running to tell you. Those that came due while it was closed or the computer slept are told as soon as it runs again, with the time they were for. During a call, a reminder shows in the window and is spoken after the call. "Remind me every weekday at 9 am to stretch" or "wake me up at 7 am every day" repeats on days of the week, but not by the hour, the month or the date. After days without Jarvis, a repeating one is told once, and cancelling it ends all of it. They are kept in `reminders.toml` beside `memory.toml`. `reminders = false` turns this off.
- **Working in apps**: Jarvis can read an open window, click, type, press keys, scroll and draw, so "what does this page say?", "draw a house in Paint" or "type npm test in the terminal" need no code of their own. It reads through the interface Windows has for screen readers and sends what it read to the AI model with passwords, keys and card numbers hidden. Where words are not enough, such as for a drawing, it looks at a picture of that one window with the same things blacked out, and keeps none. It asks before it sends, deletes, pays or installs something, never types passwords, and never looks into the apps in `never_look_into`. In a terminal, a line runs at once unless it could do harm, by the same rules as commands. `hands = false` turns all of this off.
- **Words on the screen**: the orb tells by its colour what goes on. Words appear when Jarvis needs your yes or when you typed; `show_words = true` shows them always.
- **Log**: `build/jarvis/jarvis.log` holds what you asked, what Jarvis answered, how long it took, and every failure or crash. It stays on this computer, and only you can read it. When Jarvis starts and it is over 5 MB, a new one begins and one old one is kept. Set `log_words = false` in `jarvis.toml` to leave the words out. To follow it: `tail -f build/jarvis/jarvis.log`.
- **No exe is added to Windows**: Microsoft's own `dotnet` runs a small package from this folder. WebView2 keeps its files in `%LOCALAPPDATA%\VoiceAssistant`.

## How it is built

Jarvis is built as ports and adapters (hexagonal architecture). The core decides everything, and says in its own words what it needs from the world: these are the ports. An adapter connects one thing in the world to such a port, so each can be replaced or added by itself. `internal/architecture_test.go` fails as soon as a part uses something it should not know.

| Core (`internal/core`) | Decides | Its ports |
|---|---|---|
| `commands` | What an everyday request means, by its wording alone | |
| `assistant` | Plain commands first, then the AI model, one step at a time | `Doer` |
| `models` | What an AI model is asked and answers | `Model` |
| `tools` | What needs a yes, what only reads, what is hidden, and what goes on in the background | `Box`, `Job` |
| `memory` | What is remembered, and what never is | `Store` |
| `reminders` | When a timer or reminder is due, and what is said then | `Store` |
| `desktop` | How apps and windows are found and used, and what needs a yes there | `System`, `Screen` |
| `voice` | The spoken conversation: its name, follow-ups, calls | `Ears`, `Mouth`, `Speakers` |
| `screen`, `work`, `consent` | What the window shows, the work list, and a yes from a no | |

| Adapter (`internal/adapters`) | Connects |
|---|---|
| `llm` | AI models, replaceable in the settings |
| `programs`, `claudecode`, `mcpserver` | Commands and programs described in the settings, Claude Code, MCP servers |
| `memoryfile` | The files with what is remembered and what is not due yet |
| `helper`, `window` | The desktop helper and the window, one line of JSON at a time |
| `speech`, `sound` | Speech models; microphone and speakers |
| `platform` | What differs between operating systems |
| `process` | Runs programs, for the other adapters |

`internal/app` puts it all together with the settings from `jarvis.toml`. Names of apps, websites, models and programs are settings, never code. The Windows part is built the same way, in C#: `platform/windows.core` holds its rules and ports, `platform/windows` connects them to Windows and shows the window, and `platform/windows.tests` tries the rules on a pretend computer, so they run on any system. `ui` holds the page in the window, which decides what to show in `view.js` and needs no packages except for its tests (`ui/preview.html` shows every state through a local web server). `platform/online-voice` is the only Python: a small program of its own that reaches the online voice, named under `online_reader` in `jarvis.toml`.

**To add something**, no other part has to change:

| To add | Do this | What tests it |
|---|---|---|
| An AI model, website, program or MCP server | Name it in `jarvis.toml` | `jarvis -test-models` for models |
| Another kind of connection to AI models | A `Model` in `adapters/llm`, listed in `connections` | `core/models/modelstest`, the same for each kind |
| Another ability | A `tools.Box` in its own adapter, added in `app/toolkit.go` | `core/tools/toolstest`, the same for each box |
| Another operating system | Its entry in `adapters/platform`, and a desktop helper that speaks the messages in `platform/protocol.json` | Those examples, which both sides are tested against |

## Where it runs

| System | Typing, AI models, programs | Screen, window and voice |
|---|---|---|
| Windows with WSL | Yes | Yes |
| Windows alone | Compiles, except sound and speech; never tried | The helper is the same, but nothing builds it there yet |
| Linux, macOS | Linux: tested without a screen. macOS: compiles, except sound and speech; never tried | Not yet: they need a desktop helper |

Without a desktop helper Jarvis still starts, and says so when something needs the screen.

## Check

```sh
bin/check                               # format, lint, tests, coverage, other systems and the Windows part; also on GitHub for every push
```

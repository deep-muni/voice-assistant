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

## Check

```sh
bin/check                               # lint, types, tests and coverage
.venv/bin/python checks/hearing.py      # hearing, with generated voices; takes minutes
```

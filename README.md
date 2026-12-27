# ZeusAI

Zeus is a console app for programmers that runs each request step by step, and hands every step to the AI coding tool you choose for it. It uses the AI tools you already have: Claude Code, Copilot CLI, Antigravity CLI, OpenCode and Codex CLI.

## What you need

At least one of these AI tools installed and signed in. Zeus finds them on its own.

| AI tool | Plans | Website |
|---|---|---|
| Claude Code | Claude subscription | code.claude.com |
| Copilot CLI | GitHub Copilot plan, such as Student or Pro | docs.github.com/copilot |
| Antigravity CLI | free with a Google account | antigravity.google |
| OpenCode | free models, no account needed | opencode.ai |
| Codex CLI | ChatGPT account; on Windows it needs an up to date Windows and Codex to edit files | learn.chatgpt.com/docs/codex/cli |

Zeus never installs these tools, never reads their credentials and never handles payments. Each one runs through its own official command line.

## Install

Windows (PowerShell):

```powershell
irm https://raw.githubusercontent.com/facundomoya/zeusai/master/install.ps1 | iex
```

macOS and Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/facundomoya/zeusai/master/install.sh | sh
```

The builds are not signed yet, so Windows SmartScreen may warn the first time you run Zeus.

When a new version is out, Zeus shows a box as you open it. Press Enter to update; Zeus installs it and opens again.

## Use

Open a terminal in your project folder and run `zeusai`.

- **config** picks which AIs are on and which AI does each step.
- **init** opens the main screen, where you type what you want done.
- **help** lists every command and key.

## How a request works

1. **understand**: one AI reads your request, the code and any attached files. It answers questions, or asks what it needs before it plans the change.
2. **Short path**: a small, low-risk change goes straight to build, with no spec and no OK.
3. **Spec**: a big or risky change gets a spec, saved in `.zeus/specs/` in your project, with its tasks and checks. Press Enter to build it, or type what to change in it.
4. **build**: an AI writes the test first and then the code.
5. **verify**: another AI, or another model of the same one, proves every check with the project's tests, builds and linters. If a check fails, it goes back to build, up to 2 rounds. If only one model is on, it checks its own work and Zeus says so.
6. **close**: what was verified, what is pending and the next step. The short path skips it.

If an AI ends build without changing any files, or verify without checking anything, Zeus says so and tries another one. It needs git to notice it in build.

In a git repository, Zeus asks once per project whether to commit after each finished task. To change it for one request, say so in the request. Zeus commits only the files the AIs changed, and leaves out any file that already had uncommitted changes of yours.

## Commands

| Command | What it does |
|---|---|
| `/usage` | what you used of each AI and how much of your plan is left |
| `/memory` | what Zeus remembers about this project |
| `/remember <note>` | a note every AI gets with its tasks in this project |
| `/forget` | clears this project's memory |
| `/move <folder>` | work in another folder |
| `/undo` | puts back the files the last request changed (needs git) |
| `/copy` | copies the last answer |
| `/clear` | cleans the screen |
| `@file` | attaches a file to the request; the + button picks files too |

Drag with the mouse to select text in the conversation; it is copied when you let go.

## Your data

Zeus keeps its config and memory on your computer, in your user config folder under `zeusai` (`%APPDATA%\zeusai` on Windows). Nothing is sent anywhere except to the AI tools you turned on. When it opens, Zeus asks GitHub for the number of the latest version.

## Build from source

```sh
go build -o zeusai ./cmd/zeusai
```

Releases are built by the GitHub workflow in `.github/workflows/release.yml` when a tag like `v0.1.0` is pushed.

## License

MIT

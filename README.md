# Telejim

A retro-style Telegram client for the terminal (macOS and Linux). Sidebar for chats, main pane for conversation history, phosphor-green aesthetic.

## Stack

| Layer | Choice | Why |
|-------|--------|-----|
| Language | **Go 1.23+** | Single static binary, strong concurrency, easy cross-compile |
| TUI | **[Bubble Tea](https://github.com/charmbracelet/bubbletea)** + **lipgloss** | Battle-tested Elm-style loop; great split layouts and keyboard UX |
| Telegram | **[gotd/td](https://github.com/gotd/td)** | Pure-Go MTProto user client (no TDLib C++ build); async-friendly, 2FA-capable |

Alternatives considered: **Rust + ratatui** (best raw performance, heavier TDLib/bindings setup); **Python + Textual** (fastest prototype, weaker binary distribution and CPU use for always-on streaming).

## Project layout

```
telejim-cli/
├── cmd/telejim/main.go          # Entry: config, Telegram goroutine, TUI program
├── internal/
│   ├── config/                  # config.yaml + .env loading
│   ├── telegram/                # Async event loop (mock + live scaffold)
│   └── tui/                     # Bubble Tea model, retro styles
├── config.example.yaml
├── .env.example
├── go.mod
└── README.md
```

## Prerequisites

- Go 1.23 or newer
- Telegram API credentials from [my.telegram.org/apps](https://my.telegram.org/apps)

## Setup

1. Clone and enter the repo.

2. Copy config templates (do **not** commit secrets):

   ```bash
   cp config.example.yaml config.yaml
   cp .env.example .env
   ```

3. Set `api_id` and `api_hash` in `config.yaml`, or export:

   ```bash
   export TELEJIM_API_ID=12345678
   export TELEJIM_API_HASH=your_api_hash_here
   ```

4. Install dependencies and run:

   ```bash
   go mod tidy
   go run ./cmd/telejim -mock
   ```

   With `api_id` and `api_hash` in `config.yaml`, run without `-mock` to sign in (phone → code → 2FA if enabled). Session is saved under `.telejim/`.

## Configuration

| Source | Keys |
|--------|------|
| `config.yaml` | `telegram.api_id`, `telegram.api_hash`, `telegram.phone`, `session_dir`, `mock` |
| `.env` / environment | `TELEJIM_API_ID`, `TELEJIM_API_HASH`, `TELEJIM_PHONE`, `TELEJIM_SESSION_DIR`, `TELEJIM_MOCK` |

Environment variables override `config.yaml`. Session files are stored under `session_dir` (default `.telejim/`, gitignored).

## Controls (mock TUI)

| Key | Action |
|-----|--------|
| `j` / `↓` | Next chat |
| `k` / `↑` | Previous chat |
| `q` | Quit |

During login, type in the **AUTH** pane and press **Enter** to submit (Esc cancels). Add `telegram.phone` to skip the phone prompt.

## Architecture

```mermaid
flowchart LR
  subgraph main [cmd/telejim]
    CFG[config.Load]
    TG[telegram.Client.Run]
    UI[bubbletea.Program]
  end
  CFG --> TG
  CFG --> UI
  TG -->|chan Event| UI
  UI -->|Update/View| Terminal
```

- **Telegram goroutine**: `Client.Run` pushes `Event` values on a buffered channel; never blocks on the UI.
- **TUI loop**: Bubble Tea `Init` registers `waitForTGEvent`; each backend event triggers another read (non-blocking from the UI’s perspective).
- **Next steps**: Map `updates` to chat/message models and replace mock sidebar data.

## Build

```bash
go build -o telejim ./cmd/telejim
./telejim -mock
```

## License

MIT (add `LICENSE` when you choose a license.)

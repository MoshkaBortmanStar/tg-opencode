# tg-opencode

Send tasks to OpenCode via Telegram. Get results back. That's it.

**Single binary. No GUI. No Keychain. No open ports.**

## Quick Start (3 steps)

### Step 1. Create config

```bash
cd ~/programmer/project/tg-opencode
cp config.example.yaml config.yaml
```

Open `config.yaml` and fill in two things:

```yaml
telegram:
  bot_token: "7123456789:AAHx..." # ← your bot token from @BotFather
  allowed_chat_ids:
    - 123456789 # ← your chat_id from @userinfobot

opencode:
  binary: "opencode"
  working_dir: "/path/to/your/project" # ← where opencode should work
  timeout: 300
```

How to get these values:

- **bot_token**: Open Telegram → find @BotFather → send `/newbot` → copy the token
- **chat_id**: Open Telegram → find @userinfobot → send any message → copy the `Id` number

### Step 2. Build

```bash
go build -o tg-opencode ./cmd/main.go
```

This creates one file: `tg-opencode` (8.5 MB). That's the whole app.

### Step 3. Run

```bash
./tg-opencode -config config.yaml
```

You should see:

```
[main] config loaded from config.yaml
[telegram] bot started, polling for messages...
```

Now open Telegram and send `/task hello world` to your bot. Done.

---

## How to stop it

Press **Ctrl+C** in the terminal where it's running.

---

## How to run in background (starts automatically on boot)

You don't want to keep a terminal window open. Run it as a system service instead.

### macOS

```bash
# Copy binary to system location
sudo cp tg-opencode /usr/local/bin/

# Copy config
sudo mkdir -p /usr/local/etc/tg-opencode
sudo cp config.yaml /usr/local/etc/tg-opencode/
sudo chmod 600 /usr/local/etc/tg-opencode/config.yaml

# Enable auto-start
cp deploy/dev.moshkabortman.tg-opencode.plist ~/Library/LaunchAgents/
launchctl load ~/Library/LaunchAgents/dev.moshkabortman.tg-opencode.plist
```

Now it runs in background and starts on every login.

**Stop:** `launchctl stop dev.moshkabortman.tg-opencode`

**Start:** `launchctl start dev.moshkabortman.tg-opencode`

**Remove:** `launchctl unload ~/Library/LaunchAgents/dev.moshkabortman.tg-opencode.plist`

**Logs:** `cat /tmp/tg-opencode.log`

### Linux

```bash
sudo cp tg-opencode /usr/local/bin/
sudo mkdir -p /etc/tg-opencode
sudo cp config.yaml /etc/tg-opencode/
sudo cp deploy/tg-opencode.service /etc/systemd/system/
sudo systemctl enable tg-opencode
sudo systemctl start tg-opencode
```

**Stop:** `sudo systemctl stop tg-opencode`

**Start:** `sudo systemctl start tg-opencode`

**Logs:** `journalctl -u tg-opencode -f`

**Logs:** `journalctl -u tg-opencode -f`

### Windows

```powershell
# Copy binary
Copy-Item tg-opencode.exe C:\tools\

# Copy config
mkdir C:\tools\tg-opencode
Copy-Item config.yaml C:\tools\tg-opencode\

# Run
C:\tools\tg-opencode.exe -config C:\tools\tg-opencode\config.yaml
```

**Stop:** Press `Ctrl+C`

**Auto-start on login** — create a shortcut:

1. Press `Win+R` → type `shell:startup` → Enter
2. Create shortcut to `C:\tools\tg-opencode.exe -config C:\tools\tg-opencode\config.yaml`

---

| Command              | What it does              |
| -------------------- | ------------------------- |
| `/task do something` | Run a task in OpenCode    |
| `/dir <path>`        | Set working directory     |
| `/agent <name>`      | Select agent              |
| `/agents`            | List available agents     |
| `/cancel`            | Kill current task         |
| `/status`            | Show what's happening now |
| `/help`              | Show help                 |

---

## How it works

```
You in Telegram         tg-opencode           OpenCode
      │                      │                     │
      │  /task fix bug       │                     │
      │─────────────────────►│  start process      │
      │                      │────────────────────►│
      │  "Still working..."  │                     │
      │◄─────────────────────│  (progress updates) │
      │                      │                     │
      │  "Done in 15s"       │  process finished   │
      │◄─────────────────────│◄────────────────────│
```

## Security

- **Chat ID whitelist** — only your Telegram account can send commands
- **No web server** — no inbound ports, uses long polling
- **No Keychain** — bot token in config.yaml, protected by file permissions (`chmod 600`)
- **Timeout** — if OpenCode hangs, it gets killed after 300 seconds
- **Graceful shutdown** — clean stop on Ctrl+C or system shutdown

## Cross-compilation

The default `go build` produces a binary for your current OS. To build for others:

```bash
# Linux (ARM64 — Raspberry Pi, AWS Graviton)
GOOS=linux GOARCH=arm64 go build -o tg-opencode-linux-arm64 ./cmd/main.go

# Linux (AMD64)
GOOS=linux GOARCH=amd64 go build -o tg-opencode-linux-amd64 ./cmd/main.go

# Windows (AMD64)
GOOS=windows GOARCH=amd64 go build -o tg-opencode.exe ./cmd/main.go
```

No code changes needed. Go handles it.

## Project structure

```
tg-opencode/
├── cmd/main.go                      # Entry point
├── internal/
│   ├── config/config.go             # Configuration
│   ├── telegram/bot.go              # Telegram bot
│   └── opencode/process.go          # OpenCode process manager
├── deploy/
│   ├── dev.moshkabortman...plist  # macOS auto-start
│   └── tg-opencode.service          # Linux systemd
├── config.example.yaml
├── go.mod
└── go.sum
```

# JEP Watcher - Go Microservice Implementation Plan

## Overview
A Go microservice that monitors Java JEPs at https://openjdk.org/jeps/0 for changes (new JEPs, status changes, content modifications), stores state in JSON files, and sends notifications to Telegram with AI-generated summaries via Claude API.

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                     JEP Watcher Service                     │
├─────────────────────────────────────────────────────────────┤
│  Scheduler (cron-like, configurable interval)               │
│     │                                                       │
│     ▼                                                       │
│  ┌──────────────┐    ┌──────────────┐    ┌──────────────┐  │
│  │ JEP Scraper  │───▶│ Change       │───▶│ Notifier     │  │
│  │ (HTTP fetch) │    │ Detector     │    │ (Telegram)   │  │
│  └──────────────┘    └──────────────┘    └──────────────┘  │
│         │                   │                   │           │
│         ▼                   ▼                   ▼           │
│  ┌──────────────┐    ┌──────────────┐    ┌──────────────┐  │
│  │ HTML Parser  │    │ JSON Storage │    │ Claude API   │  │
│  │ (goquery)    │    │ (file-based) │    │ (diff gen)   │  │
│  └──────────────┘    └──────────────┘    └──────────────┘  │
└─────────────────────────────────────────────────────────────┘
```

## Project Structure

```
jep-watcher/
├── cmd/
│   └── jep-watcher/
│       └── main.go              # Entry point
├── internal/
│   ├── config/
│   │   └── config.go            # Configuration loading
│   ├── scraper/
│   │   ├── scraper.go           # HTTP fetching & HTML parsing
│   │   └── scraper_test.go
│   ├── storage/
│   │   ├── storage.go           # JSON file storage
│   │   └── storage_test.go
│   ├── detector/
│   │   ├── detector.go          # Change detection logic
│   │   └── detector_test.go
│   ├── notifier/
│   │   ├── telegram.go          # Telegram notifications
│   │   └── telegram_test.go
│   ├── claude/
│   │   ├── client.go            # Claude API integration
│   │   └── client_test.go
│   └── scheduler/
│       └── scheduler.go         # Periodic task execution
├── data/                        # Runtime data (gitignored)
│   ├── jeps.json                # Current JEP index state
│   └── jeps/                    # Individual JEP contents
│       ├── 528.json
│       └── ...
├── config.yaml                  # Configuration file
├── go.mod
├── go.sum
├── Makefile
└── README.md
```

## Data Models

### JEP Index Entry
```go
type JEPEntry struct {
    Number    int       `json:"number"`
    Title     string    `json:"title"`
    Status    string    `json:"status"`    // Draft, Submitted, Candidate, etc.
    Type      string    `json:"type"`      // Feature, Informational, Process
    Component string    `json:"component"` // JDK version or component
    URL       string    `json:"url"`
    LastCheck time.Time `json:"last_check"`
}
```

### JEP Full Content
```go
type JEPContent struct {
    Number      int               `json:"number"`
    Title       string            `json:"title"`
    Metadata    map[string]string `json:"metadata"`  // Owner, Type, Status, etc.
    Content     string            `json:"content"`   // Full text content
    ContentHash string            `json:"content_hash"` // MD5/SHA256 for quick comparison
    Created     time.Time         `json:"created"`   // JEP creation date from metadata
    Updated     time.Time         `json:"updated"`   // JEP last update date from metadata
    FetchedAt   time.Time         `json:"fetched_at"`
}
```

### Change Event
```go
type ChangeType string

const (
    ChangeTypeNew       ChangeType = "new"
    ChangeTypeStatus    ChangeType = "status"
    ChangeTypeContent   ChangeType = "content"
    ChangeTypeWithdrawn ChangeType = "withdrawn"  // JEP removed from index
)

type ChangeEvent struct {
    Type       ChangeType
    JEPNumber  int
    JEPTitle   string
    OldValue   string  // For status: old status. For content: old content
    NewValue   string  // For status: new status. For content: new content
    DetectedAt time.Time
}
```

## Implementation Steps

### Step 1: Project Setup
- Initialize Go module (`go mod init github.com/user/jep-watcher`)
- Create directory structure
- Add dependencies:
  - `github.com/PuerkitoBio/goquery` - HTML parsing
  - `github.com/go-telegram-bot-api/telegram-bot-api/v5` - Telegram
  - `github.com/liushuangls/go-anthropic/v2` - Claude API
  - `gopkg.in/yaml.v3` - Config parsing
  - `github.com/rs/zerolog` - Structured logging

### Step 2: Configuration (`internal/config/config.go`)
- Load YAML config file with env var overrides
- Config structure:
  ```go
  type Config struct {
      CheckInterval    time.Duration `yaml:"check_interval"`    // default: 1h
      DataDir          string        `yaml:"data_dir"`          // default: ./data
      Telegram         TelegramConfig
      Claude           ClaudeConfig
      JEPBaseURL       string        `yaml:"jep_base_url"`
      MaxConcurrency   int           `yaml:"max_concurrency"`   // parallel fetches
  }
  ```
- Environment variables: `TELEGRAM_BOT_TOKEN`, `TELEGRAM_CHAT_ID`, `CLAUDE_API_KEY`

### Step 3: HTML Scraper (`internal/scraper/scraper.go`)
- `FetchIndex()` - Parse https://openjdk.org/jeps/0
  - Extract all JEP entries with number, title, status, type
  - Handle different table sections (In-flight, Submitted, Draft, Delivered, etc.)
- `FetchJEP(number int)` - Parse individual JEP page
  - Extract metadata (Owner, Status, Type, etc.)
  - **Extract `Created` and `Updated` dates** (format: YYYY/MM/DD)
  - Extract full content text
  - Compute content hash

### Step 4: Storage Layer (`internal/storage/storage.go`)
- `LoadIndex() / SaveIndex()` - Manage `data/jeps.json`
- `LoadJEP(number) / SaveJEP(jep)` - Manage `data/jeps/{number}.json`
- Atomic writes (write to temp file, then rename)
- Create directories if missing

### Step 5: Change Detector (`internal/detector/detector.go`)
- Compare current index with stored index
- Detect:
  1. **New JEPs**: JEP number exists in current but not in stored
  2. **Status changes**: Same JEP number, different status
  3. **Content changes**: Use `Updated` date as primary indicator - if date changed, fetch and compare content hash
  4. **Withdrawn JEPs**: JEP number exists in stored but not in current
- **Optimization**: Only fetch full JEP content when `Updated` date differs from stored version
- Return list of `ChangeEvent` objects
- On first run (no stored state), capture all JEPs silently without generating events

### Step 6: Claude Integration (`internal/claude/client.go`)
- Use Claude Haiku model (`claude-3-5-haiku-latest`)
- `GenerateDiffSummary(oldContent, newContent string) string`
- Prompt template:
  ```
  Compare these two versions of a Java JEP and provide a brief, human-readable
  summary of what changed. Focus on the most significant changes.

  Previous version:
  {old_content}

  New version:
  {new_content}

  Summarize the changes in 2-3 sentences.
  ```

### Step 7: Telegram Notifier (`internal/notifier/telegram.go`)
- Initialize bot with token
- `NotifyNewJEP(jep JEPEntry, summary string)`
- `NotifyStatusChange(event ChangeEvent, summary string)`
- `NotifyContentChange(event ChangeEvent, summary string)`
- `NotifyWithdrawn(event ChangeEvent)`
- Format messages with Markdown:
  ```
  New JEP: JEP 528
  Post-Mortem Crash Analysis with jcmd
  Status: Candidate
  [Read more](https://openjdk.org/jeps/528)

  Status Change: JEP 528
  Post-Mortem Crash Analysis with jcmd
  Draft -> Candidate
  [Read more](https://openjdk.org/jeps/528)

  Content Updated: JEP 528
  {Claude-generated summary}
  [Read more](https://openjdk.org/jeps/528)

  JEP Withdrawn: JEP 123
  Some feature that was removed
  ```

### Step 8: Scheduler (`internal/scheduler/scheduler.go`)
- Simple ticker-based scheduler
- Graceful shutdown handling
- Initial run on startup, then periodic

### Step 9: Main Orchestration (`cmd/jep-watcher/main.go`)
- Load configuration
- Initialize all components
- Run initial scan (capture current state if first run)
- Start scheduler loop:
  1. Fetch current JEP index
  2. Detect new JEPs and status changes
  3. For each changed JEP, fetch full content
  4. Detect content changes
  5. Generate Claude summaries for changes
  6. Send Telegram notifications
  7. Save updated state
- Handle SIGINT/SIGTERM for graceful shutdown

## Configuration File Example

```yaml
# config.yaml
check_interval: 1h
data_dir: ./data
max_concurrency: 5

jep_base_url: https://openjdk.org/jeps

telegram:
  # Token and chat_id from environment variables
  # TELEGRAM_BOT_TOKEN, TELEGRAM_CHAT_ID

claude:
  # API key from CLAUDE_API_KEY environment variable
  model: claude-3-5-haiku-latest
  max_tokens: 500
```

## Key Implementation Notes

1. **Rate limiting**: Add delays between HTTP requests to avoid overwhelming openjdk.org
2. **Error handling**: Retry logic for transient HTTP failures
3. **Logging**: Structured logging with zerolog for observability
4. **First run**: On first run, capture all JEPs without sending notifications
5. **Content extraction**: Strip HTML, keep meaningful text for diff comparison
6. **Graceful degradation**: If Claude API fails, send notification without summary

## Files to Create

1. `go.mod` - Module definition
2. `cmd/jep-watcher/main.go` - Entry point
3. `internal/config/config.go` - Configuration
4. `internal/scraper/scraper.go` - HTML scraping
5. `internal/storage/storage.go` - File-based storage
6. `internal/detector/detector.go` - Change detection
7. `internal/claude/client.go` - Claude API client
8. `internal/notifier/telegram.go` - Telegram notifications
9. `internal/scheduler/scheduler.go` - Periodic execution
10. `config.yaml` - Default configuration
11. `Makefile` - Build and run commands

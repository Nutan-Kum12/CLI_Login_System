# 🔐 CLI Login System

A secure, interactive command-line authentication system built with **Go 1.25** and **MySQL 8.4**. Supports user registration, login/logout, session management, account lockout protection, and optional **TOTP-based two-factor authentication** with QR code provisioning.

---

## ✨ Features

| Feature                   | Description                                                                |
| ------------------------- | -------------------------------------------------------------------------- |
| **User Registration**     | Create accounts with bcrypt-hashed passwords                               |
| **Secure Login / Logout** | Session-based authentication with SHA-256 hashed tokens                    |
| **TOTP Two-Factor Auth**  | Enable/disable 2FA using Google Authenticator or any TOTP app              |
| **QR Code Provisioning**  | Scan a terminal-rendered QR code to set up 2FA — no browser needed         |
| **Account Lockout**       | Auto-locks accounts after configurable failed login attempts               |
| **Session Expiry**        | Sessions auto-expire after a configurable timeout                          |
| **Auto Migrations**       | Database schema is applied automatically on startup                        |
| **Interactive CLI**       | Tab-completion, command history, and masked password input via `readline`  |
| **Docker Ready**          | Ship with `Dockerfile` and `docker-compose.yml` for one-command deployment |
| **Graceful Shutdown**     | Handles `SIGINT` / `SIGTERM` for clean process termination                 |

---

## 📋 Prerequisites

- **Go** ≥ 1.25 — [download](https://go.dev/dl/)
- **MySQL** ≥ 8.0 — running instance accessible on `127.0.0.1:3306` (or Docker)
- **Docker & Docker Compose** — _(optional, for containerized setup)_

---

## 🚀 Getting Started

### Option A — Run Locally (with an existing MySQL instance)

#### 1. Clone the repository

```bash
git clone https://github.com/<your-username>/CLI_Login_System.git
cd CLI_Login_System
```

#### 2. Create a MySQL database and user

```sql
CREATE DATABASE cli_login_system;
CREATE USER 'cli_user'@'%' IDENTIFIED BY 'cli_password';
GRANT ALL PRIVILEGES ON cli_login_system.* TO 'cli_user'@'%';
FLUSH PRIVILEGES;
```

#### 3. Configure environment variables

Copy the sample `.env` and adjust values if your MySQL credentials or host differ:

```env
DATABASE_URL=cli_user:cli_password@tcp(127.0.0.1:3306)/cli_login_system?parseTime=true
SESSION_TIMEOUT_MINUTES=30
LOCKOUT_THRESHOLD=5
LOCKOUT_DURATION_MINUTES=15
TOTP_ISSUER=CLI Login System
```

#### 4. Build and run

```bash
# Run directly
go run ./cmd/cli-login-system

# — or — build a binary first
go build -o bin/cli-login-system ./cmd/cli-login-system

# Linux / macOS
./bin/cli-login-system

# Windows
.\bin\cli-login-system.exe
```

> **Note:** Database tables (`users`, `sessions`) are created automatically on first start — no manual migration step is needed.

---

### Option B — Run with Docker Compose (recommended for quick start)

This spins up both MySQL 8.4 and the app container:

```bash
# Build and start (foreground)
docker-compose up --build

# — or — start in the background, then attach interactively
docker-compose up -d --build
docker attach cli-login-app

# To get a shell inside the running container instead:
docker exec -it cli-login-app sh
./cli-login-system

# To run a single interactive session without detaching:
docker-compose run --rm app
```

To stop everything:

```bash
docker-compose down            # stop containers
docker-compose down -v         # stop containers AND delete the MySQL data volume
```


---

## 💻 CLI Commands Reference

Once the app is running, you will see an interactive `>` prompt. Type `help` to see available commands.

### Before Login

| Command | Usage | Description |
|---|---|---|
| `register` | `register` or `register <user> <pass>` | Create a new account |
| `login` | `login` or `login <user> <pass> [mfa]` | Authenticate and start a session |
| `help` | `help` | Show available commands |
| `exit` | `exit` or `quit` | Exit the application |

### After Login

| Command | Usage | Description |
|---|---|---|
| `whoami` | `whoami` | Display current user details and session info |
| `enable-2fa` | `enable-2fa` | Generate a TOTP secret, display QR code, and confirm with a code |
| `disable-2fa` | `disable-2fa` | Turn off two-factor authentication |
| `logout` | `logout` | Revoke the current session and return to guest prompt |
| `help` | `help` | Show available commands (context-aware) |
| `exit` | `exit` or `quit` | Exit the application |

### Example Session

```

> register
> register username: alice
> password: **\*\*\*\***
> User registered successfully.

> login
> username: alice
> password: **\*\*\*\***
> mfa code (leave blank if not enabled):
> Login successful.
> Current user details:
> Username: alice
> Registration date: 2026-07-31T10:00:00Z
> MFA status: disabled
> Session expiration time: 2026-07-31T10:30:00Z
> Last login time: 2026-07-31T10:00:00Z

alice> enable-2fa
2FA secret generated.
Scan the QR code below using Google Authenticator or Microsoft Authenticator:
QR code Image

Secret (backup): JBSWY3DPEHPK3PXP
Enter a current TOTP code to confirm enablement: 123456
2FA enabled successfully.

alice> logout
Logged out successfully.

> exit

```

---

## ⚙️ Environment Variables

All configuration is loaded from a `.env` file (or real environment variables). Every variable has a sensible default so the app runs out of the box with a local MySQL.

| Variable | Default | Description |
|---|---|---|
| `DATABASE_URL` | *(see below)* | MySQL DSN (Data Source Name) |
| `SESSION_TIMEOUT_MINUTES` | `30` | Minutes before a login session expires |
| `LOCKOUT_THRESHOLD` | `5` | Failed login attempts before account lockout |
| `LOCKOUT_DURATION_MINUTES` | `15` | Minutes the account stays locked |
| `TOTP_ISSUER` | `CLI Login System` | Issuer name shown in authenticator apps |

> **`DATABASE_URL` default:**
> ```
> cli_user:cli_password@tcp(127.0.0.1:3306)/cli_login_system?parseTime=true
> ```

For Docker Compose, the `.env.docker` file adds MySQL container variables:

| Variable | Default | Description |
|---|---|---|
| `MYSQL_ROOT_PASSWORD` | `rootpassword` | Root password for the MySQL container |
| `MYSQL_DATABASE` | `cli_login_system` | Database created on first container start |
| `MYSQL_USER` | `cli_user` | Application database user |
| `MYSQL_PASSWORD` | `cli_password` | Application database password |

---

## 🗄️ Database Schema

Two tables are created automatically via embedded SQL migrations on startup:

### `users`

| Column | Type | Description |
|---|---|---|
| `id` | `BIGINT` (PK, auto-increment) | Unique user identifier |
| `username` | `VARCHAR(255)` (unique) | Login name |
| `password_hash` | `VARCHAR(255)` | bcrypt hash of the password |
| `mfa_enabled` | `BOOLEAN` | Whether TOTP 2FA is active |
| `mfa_secret` | `VARCHAR(255)` (nullable) | TOTP secret key |
| `created_at` | `DATETIME` | Account creation timestamp |
| `last_login_at` | `DATETIME` (nullable) | Most recent successful login |
| `failed_attempts` | `INTEGER` | Consecutive failed login count |
| `locked_until` | `DATETIME` (nullable) | Account lockout expiry |

### `sessions`

| Column | Type | Description |
|---|---|---|
| `id` | `BIGINT` (PK, auto-increment) | Unique session identifier |
| `user_id` | `BIGINT` (FK → users) | Owning user |
| `token_hash` | `VARCHAR(255)` (unique) | SHA-256 hash of the session token |
| `expires_at` | `DATETIME` | Session expiration timestamp |
| `revoked_at` | `DATETIME` (nullable) | When the session was explicitly revoked |
| `created_at` | `DATETIME` | Session creation timestamp |

A `schema_migrations` table tracks which migrations have been applied.

---

## 🔒 Security Design

| Mechanism | Implementation |
|---|---|
| **Password Hashing** | `bcrypt` with default cost (`golang.org/x/crypto/bcrypt`) |
| **Session Tokens** | 32 bytes of `crypto/rand`, base64url-encoded; stored as SHA-256 hash |
| **TOTP (2FA)** | RFC 6238 via `github.com/pquerna/otp`, verified server-side |
| **Account Lockout** | Failed counter incremented per wrong attempt; account locked after threshold, auto-unlocks after duration |
| **SQL Injection** | All queries use parameterized statements — no string interpolation |
| **Multi-stage Docker** | Final image runs as non-root `app` user on Alpine |

---

## 🧪 Running Tests

```bash
# Run all tests
go test ./...

# Run with verbose output
go test -v ./...

# Run a specific package
go test ./internal/security/...
go test ./internal/config/...
```

Current test coverage includes:

- `internal/security` — password hashing and verification
- `internal/config` — default config loading

---

## 📦 Project Structure

```
CLI_Login_System/
├── cmd/
│   └── cli-login-system/
│       └── main.go                  # Entry point — wires config, DB, service, and CLI
├── internal/
│   ├── cli/
│   │   └── cli.go                   # Interactive REPL, command dispatch, readline integration
│   ├── config/
│   │   ├── config.go                # Loads .env file + environment variables into Config struct
│   │   └── config_test.go           # Tests for default config values
│   ├── model/
│   │   └── model.go                 # User and Session domain models
│   ├── security/
│   │   ├── password.go              # bcrypt hash / verify helpers
│   │   ├── password_test.go         # Password hashing round-trip tests
│   │   └── totp.go                  # TOTP secret generation and validation
│   ├── service/
│   │   └── auth.go                  # Core auth logic: register, login, 2FA, sessions, lockout
│   └── store/
│       ├── store.go                 # MySQL connection, migration runner, nullable scan helpers
│       └── migrations/
│           └── 001_init.sql         # Creates users and sessions tables
├── .env                             # Local environment variables (git-ignored)
├── .env.docker                      # Docker Compose environment variables (git-ignored)
├── .dockerignore                    # Files excluded from Docker build context
├── .gitignore                       # Git-ignored files
├── Dockerfile                       # Multi-stage build: Go builder → Alpine runtime
├── docker-compose.yml               # MySQL 8.4 + app service with healthcheck
├── go.mod                           # Go module definition and direct dependencies
└── go.sum                           # Dependency checksums
```

---

## 📚 Dependencies

| Package                                                                    | Purpose                                         |
| -------------------------------------------------------------------------- | ----------------------------------------------- |
| [`github.com/go-sql-driver/mysql`](https://github.com/go-sql-driver/mysql) | MySQL database driver                           |
| [`github.com/chzyer/readline`](https://github.com/chzyer/readline)         | Interactive CLI with tab-completion and history |
| [`github.com/mattn/go-shellwords`](https://github.com/mattn/go-shellwords) | Shell-style argument parsing                    |
| [`github.com/pquerna/otp`](https://github.com/pquerna/otp)                 | TOTP generation and validation (RFC 6238)       |
| [`github.com/mdp/qrterminal/v3`](https://github.com/mdp/qrterminal)        | Terminal QR code rendering for 2FA setup        |
| [`golang.org/x/crypto`](https://pkg.go.dev/golang.org/x/crypto)            | bcrypt password hashing                         |

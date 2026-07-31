package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"cli-login-system/internal/config"
	"cli-login-system/internal/service"

	"github.com/chzyer/readline"
	"github.com/mattn/go-shellwords"
	"github.com/mdp/qrterminal/v3"
	"github.com/pquerna/otp/totp"
)

type App struct {
	auth    *service.AuthService
	cfg     config.Config
	session string
	user    string
	loginAt time.Time
}

func NewApp(auth *service.AuthService, cfg config.Config) *App {
	return &App{auth: auth, cfg: cfg}
}

func (a *App) Run(ctx context.Context) error {
	// fmt.Println("Run() entered")
	completer := readline.NewPrefixCompleter(
		readline.PcItem("help"),
		readline.PcItem("exit"),
		readline.PcItem("register"),
		readline.PcItem("login"),
		readline.PcItem("whoami"),
		readline.PcItem("enable-2fa"),
		readline.PcItem("disable-2fa"),
		readline.PcItem("logout"),
	)
	// fmt.Println("Creating readline")
	rl, err := readline.NewEx(&readline.Config{
		Prompt:          "> ",
		HistoryFile:     ".cli_login_history",
		AutoComplete:    completer,
		InterruptPrompt: "^C",
		EOFPrompt:       "exit",
		EnableMask:      false,
	})
	// fmt.Println("Readline created")
	if err != nil {
		return err
	}
	defer rl.Close()

	writer := bufio.NewWriter(os.Stdout)
	defer writer.Flush()

	for {
		if err := a.ensureSession(ctx); err != nil && err != service.ErrNoActiveSession {
			fmt.Fprintln(writer, err)
			_ = writer.Flush()
		}

		prompt := "> "
		if a.session != "" {
			prompt = fmt.Sprintf("%s> ", a.user)
		}
		rl.SetPrompt(prompt)
		// fmt.Println("Entering loop")
		line, err := rl.Readline()
		if err != nil {
			if err == readline.ErrInterrupt {
				return nil // Exit the application
			}
			if errors.Is(err, io.EOF) || strings.Contains(strings.ToLower(err.Error()), "exit") {
				return nil
			}
			return err
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		if err := a.execute(ctx, rl, line, writer); err != nil {
			if errors.Is(err, io.EOF) || err == readline.ErrInterrupt {
				return nil
			}

			fmt.Fprintln(writer, err)
			_ = writer.Flush()
			continue
		}
	}
}

func (a *App) execute(ctx context.Context, rl *readline.Instance, line string, writer *bufio.Writer) error {
	parser := shellwords.NewParser()
	args, err := parser.Parse(line)
	if err != nil {
		return err
	}
	cmd := strings.ToLower(args[0])
	args = args[1:]

	switch cmd {
	case "help":
		a.printHelp(writer)
		return nil
	case "exit", "quit":
		return io.EOF
	case "register":
		return a.register(ctx, rl, args, writer)
	case "login":
		return a.login(ctx, rl, args, writer)
	case "whoami":
		return a.whoami(ctx, writer)
	case "enable-2fa":
		return a.enable2FA(ctx, rl, writer)
	case "disable-2fa":
		return a.disable2FA(ctx, writer)
	case "logout":
		return a.logout(ctx, writer)
	default:
		return fmt.Errorf("unknown command: %s", cmd)
	}
}

func (a *App) printHelp(writer *bufio.Writer) {
	if a.session == "" {
		fmt.Fprintln(writer, "Available commands: register, login, help, exit")
	} else {
		fmt.Fprintln(writer, "Available commands: whoami, enable-2fa, disable-2fa, logout, help, exit")
	}
	_ = writer.Flush()
}

func (a *App) register(ctx context.Context, rl *readline.Instance, args []string, writer *bufio.Writer) error {
	username, password, err := readCredentials(args, rl, "register")
	if err != nil {
		return err
	}
	if err := a.auth.Register(ctx, username, password); err != nil {
		return err
	}
	fmt.Fprintln(writer, "User registered successfully.")
	return writer.Flush()
}
func (a *App) login(ctx context.Context, rl *readline.Instance, args []string, writer *bufio.Writer) error {
	username, password, mfaCode, err := readLoginCredentials(args, rl)
	if err != nil {
		return err
	}

	for {
		result, err := a.auth.Login(ctx, username, password, mfaCode)
		if err == nil {
			a.session = result.SessionToken
			a.user = result.User.Username
			a.loginAt = time.Now()

			fmt.Fprintln(writer, "Login successful.")
			return a.displayUserDetails(ctx, writer)
		}

		if errors.Is(err, service.ErrMFARequired) {
			for {
				rl.SetPrompt("mfa code: ")
				mfaCode, err = rl.Readline()
				if err != nil {
					return err
				}

				mfaCode = strings.TrimSpace(mfaCode)
				if mfaCode != "" {
					break
				}

				fmt.Fprintln(writer, "MFA code cannot be empty.")
				_ = writer.Flush()
			}

			rl.SetPrompt("> ")
			continue
		}

		return err
	}
}
func (a *App) whoami(ctx context.Context, writer *bufio.Writer) error {
	return a.displayUserDetails(ctx, writer)
}

func (a *App) enable2FA(
	ctx context.Context,
	rl *readline.Instance,
	writer *bufio.Writer,
) error {
	secret, err := a.auth.Enable2FA(ctx, a.session)
	if err != nil {
		return err
	}

	fmt.Fprintln(writer, "2FA secret generated.")
	fmt.Fprintln(writer, "Scan the QR code below using Google Authenticator or Microsoft Authenticator:")
	_ = writer.Flush()

	config := qrterminal.Config{
		Level:      qrterminal.M,
		Writer:     os.Stdout,
		HalfBlocks: true,
		QuietZone:  1,
	}

	qrterminal.GenerateWithConfig(secret.URL(), config)

	fmt.Fprintf(writer, "\nSecret (backup): %s\n", secret.Secret())
	fmt.Fprint(writer, "Enter a current TOTP code to confirm enablement: ")

	if err := writer.Flush(); err != nil {
		return err
	}

	code, err := rl.Readline()
	if err != nil {
		return err
	}

	if !totp.Validate(strings.TrimSpace(code), secret.Secret()) {
		return service.ErrMFAInvalid
	}

	if err := a.auth.Confirm2FA(ctx, a.session, secret.Secret()); err != nil {
		return err
	}

	fmt.Fprintln(writer, "2FA enabled successfully.")
	return writer.Flush()
}

func (a *App) disable2FA(ctx context.Context, writer *bufio.Writer) error {
	if err := a.auth.Disable2FA(ctx, a.session); err != nil {
		return err
	}
	fmt.Fprintln(writer, "2FA disabled successfully.")
	return writer.Flush()
}

func (a *App) logout(ctx context.Context, writer *bufio.Writer) error {
	if err := a.auth.Logout(ctx, a.session); err != nil {
		return err
	}
	a.session = ""
	a.user = ""
	fmt.Fprintln(writer, "Logged out successfully.")
	return writer.Flush()
}

func (a *App) displayUserDetails(ctx context.Context, writer *bufio.Writer) error {
	if a.session == "" {
		return service.ErrNoActiveSession
	}
	user, session, err := a.auth.GetUserBySession(ctx, a.session)
	if err != nil {
		if err == service.ErrSessionExpired {
			a.session = ""
			a.user = ""
			return err
		}
		return err
	}
	mfaStatus := "disabled"
	if user.MFAEnabled {
		mfaStatus = "enabled"
	}
	fmt.Fprintln(writer, "Current user details:")
	fmt.Fprintf(writer, "Username: %s\n", user.Username)
	fmt.Fprintf(writer, "Registration date: %s\n", user.CreatedAt.Format(time.RFC3339))
	fmt.Fprintf(writer, "MFA status: %s\n", mfaStatus)
	fmt.Fprintf(writer, "Session expiration time: %s\n", session.ExpiresAt.Format(time.RFC3339))
	if user.LastLoginAt != nil {
		fmt.Fprintf(writer, "Last login time: %s\n", user.LastLoginAt.Format(time.RFC3339))
	} else {
		fmt.Fprintln(writer, "Last login time: not available")
	}
	return writer.Flush()
}

func (a *App) ensureSession(ctx context.Context) error {
	if a.session == "" {
		return service.ErrNoActiveSession
	}
	_, _, err := a.auth.GetUserBySession(ctx, a.session)
	if err != nil {
		if err == service.ErrSessionExpired {
			a.session = ""
			a.user = ""
		}
	}
	return err
}

func readCredentials(args []string, rl *readline.Instance, commandName string) (string, string, error) {
	if len(args) >= 2 {
		return args[0], args[1], nil
	}
	rl.SetPrompt(commandName + " username: ")
	username, err := rl.Readline()
	if err != nil {
		return "", "", err
	}

	rl.SetPrompt("password: ")
	password, err := rl.Readline()
	if err != nil {
		return "", "", err
	}

	// Restore the normal prompt
	rl.SetPrompt("> ")
	if err != nil {
		return "", "", err
	}
	return strings.TrimSpace(username), strings.TrimSpace(password), nil
}

func readLoginCredentials(args []string, rl *readline.Instance) (string, string, string, error) {
	if len(args) >= 3 {
		return args[0], args[1], args[2], nil
	}
	rl.SetPrompt("username: ")
	username, err := rl.Readline()
	if err != nil {
		return "", "", "", err
	}

	rl.SetPrompt("password: ")
	password, err := rl.Readline()
	if err != nil {
		return "", "", "", err
	}

	rl.SetPrompt("mfa code (leave blank if not enabled): ")
	mfaCode, err := rl.Readline()
	if err != nil {
		return "", "", "", err
	}

	rl.SetPrompt("> ")
	if err != nil {
		return "", "", "", err
	}
	return strings.TrimSpace(username), strings.TrimSpace(password), strings.TrimSpace(mfaCode), nil
}

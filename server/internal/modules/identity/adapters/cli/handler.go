package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"sparkpilot/server/internal/modules/identity/application"
	"strings"
	"time"
)

func Run(args []string, service *application.Service, output io.Writer, defaultBaseURL string) error {
	if len(args) == 0 {
		return errors.New("expected recovery-session or transfer")
	}
	switch args[0] {
	case "recovery-session":
		flags := flag.NewFlagSet("admin recovery-session", flag.ContinueOnError)
		flags.SetOutput(output)
		ttl := flags.Duration("ttl", application.DefaultRecoveryTTL, "single-use link validity")
		baseURL := flags.String("base-url", defaultBaseURL, "backend public base URL")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		parsed, err := url.Parse(strings.TrimRight(*baseURL, "/"))
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return errors.New("base-url must be an absolute HTTP(S) URL")
		}
		token, user, expires, err := service.CreateAdminRecoveryToken(*ttl)
		if err != nil {
			return err
		}
		parsed.Path = strings.TrimRight(parsed.Path, "/") + "/api/v1/auth/recovery"
		query := parsed.Query()
		query.Set("token", token)
		parsed.RawQuery = query.Encode()
		fmt.Fprintf(output, "administrator: %s\nexpires_at: %s\nrecovery_url: %s\n", user.Account, expires.UTC().Format(time.RFC3339), parsed.String())
		return nil
	case "transfer":
		flags := flag.NewFlagSet("admin transfer", flag.ContinueOnError)
		flags.SetOutput(output)
		account := flags.String("to-account", "", "verified platform account that will become administrator")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if err := service.TransferAdministrator(*account); err != nil {
			return err
		}
		fmt.Fprintf(output, "administrator transferred to platform account %s; previous sessions were revoked\n", *account)
		return nil
	default:
		return fmt.Errorf("unknown admin command %q", args[0])
	}
}

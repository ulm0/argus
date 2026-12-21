package cmd

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/ulm0/argus/internal/config"
)

func NewGenerateCmd() *cobra.Command {
	var (
		output string
		force  bool
	)

	c := &cobra.Command{
		Use:   "generate",
		Short: "Generate an initial config.yaml template",
		Long: `Generate a modifiable initial config.yaml file.

This command does not install anything; it only writes the template configuration.
After editing the file, run "sudo argus setup" to install the system.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			content := buildGenerateContent(currentUser(), newCredentials())

			resolvedOut, err := resolveGenerateOutputPath(output)
			if err != nil {
				return err
			}

			wrote, err := writeGenerateConfig(resolvedOut, content, force)
			if err != nil {
				return err
			}

			if wrote {
				fmt.Printf("[+] Config generated at %s\n", resolvedOut)
				printCredentialsHint(resolvedOut)
				printGenerateNotice(resolvedOut)
				return nil
			}

			fmt.Printf("[!] Config already exists at %s — not overwritten.\n", resolvedOut)
			fmt.Println("    Use --force to overwrite.")
			return nil
		},
	}

	c.Flags().StringVarP(&output, "output", "o", "", "output path for config.yaml (default: <dir>/config.yaml)")
	c.Flags().BoolVarP(&force, "force", "f", false, "overwrite config.yaml if it already exists")
	return c
}

func resolveGenerateOutputPath(output string) (string, error) {
	if output != "" {
		return expandPath(output), nil
	}

	installDir := setupDefaultDir()
	return filepath.Join(installDir, "config.yaml"), nil
}

func expandPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return p
	}
	p = os.ExpandEnv(p)
	if p == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
		return p
	}
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(p, "~/"))
		}
	}
	return p
}

// initialCredentials are the per-device passwords a new config.yaml gets, so
// no two installs share the template's sample values.
type initialCredentials struct {
	Samba, APPassphrase, WebPassword string
}

func newCredentials() initialCredentials {
	return initialCredentials{
		Samba:        randomPassword(12),
		APPassphrase: randomPassword(12), // WPA2 needs at least 8
		WebPassword:  randomPassword(12),
	}
}

// randomPassword draws from lowercase letters and digits without look-alikes
// (no i, l, o, 0, 1), so it can be typed on a phone.
func randomPassword(n int) string {
	const alphabet = "abcdefghjkmnpqrstuvwxyz23456789"
	b := make([]byte, n)
	for i := range b {
		k, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			panic(err) // crypto/rand does not fail on Linux
		}
		b[i] = alphabet[k.Int64()]
	}
	return string(b)
}

// printCredentialsHint says where the generated credentials are. They are not
// printed: setup's output can end up in logs, and config.yaml is mode 0600.
func printCredentialsHint(cfgPath string) {
	fmt.Printf("\n  Generated a random web password (user %s), Samba password and AP passphrase.\n"+
		"  Read them with:\n"+
		"    sudo grep -E 'auth_password|samba_password|passphrase' %s\n",
		config.DefaultAuthUsername, cfgPath)
}

// buildGenerateContent renders the initial config.yaml template for the given
// target user, with its own credentials in place of the sample ones.
func buildGenerateContent(targetUser string, c initialCredentials) string {
	return withCredentials(defaultConfigYAML, targetUser, c)
}

// withCredentials puts this device's user and credentials in place of the template's samples in content.
func withCredentials(content, targetUser string, c initialCredentials) string {
	return strings.NewReplacer(
		"target_user: pi", "target_user: "+targetUser,
		"samba_password: "+config.DefaultSambaPassword, "samba_password: "+c.Samba,
		"passphrase: "+config.DefaultAPPassphrase, "passphrase: "+c.APPassphrase,
		"auth_password: "+config.DefaultAuthPassword, "auth_password: "+c.WebPassword,
	).Replace(content)
}

func printGenerateNotice(outPath string) {
	fmt.Printf("\n  Edit the file to set your credentials and preferences:\n" +
		"    - offline_ap.ssid\n" +
		"    - telegram.bot_token / chat_id (optional)\n" +
		"\n  When ready, run:\n" +
		"    sudo argus setup\n")
}

// writeGenerateConfig writes content to path.
// It is atomic (temp file + rename) and never requires root privileges.
//
// Returns wrote=true when the file was created/overwritten, wrote=false when it already existed and force=false.
func writeGenerateConfig(path, content string, force bool) (wrote bool, err error) {
	if !force {
		if _, err := os.Stat(path); err == nil {
			return false, nil
		} else if err != nil && !os.IsNotExist(err) {
			return false, err
		}
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return false, fmt.Errorf("create output directory: %w", err)
	}

	base := filepath.Base(path)
	tmpPrefix := "." + base + ".tmp-"
	f, err := os.CreateTemp(dir, tmpPrefix)
	if err != nil {
		return false, fmt.Errorf("create temp file: %w", err)
	}

	tmpName := f.Name()
	defer func() {
		// If rename succeeded, tmpName no longer exists, and os.Remove becomes a no-op.
		_ = os.Remove(tmpName)
	}()

	if _, err := f.WriteString(content); err != nil {
		_ = f.Close()
		return false, fmt.Errorf("write temp file: %w", err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return false, fmt.Errorf("sync temp file: %w", err)
	}
	if err := f.Close(); err != nil {
		return false, fmt.Errorf("close temp file: %w", err)
	}

	if err := os.Chmod(tmpName, 0600); err != nil {
		return false, fmt.Errorf("chmod temp file: %w", err)
	}

	if err := os.Rename(tmpName, path); err != nil {
		return false, fmt.Errorf("rename temp file: %w", err)
	}

	return true, nil
}

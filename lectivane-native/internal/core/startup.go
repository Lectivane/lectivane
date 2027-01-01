package core

import (
	"fmt"
	"net"
	"strings"
)

const wordmark = " _              _   _\n" +
	"| |    ___  ___| |_(_)_   ____ _ _ __   ___\n" +
	"| |   / _ \\/ __| __| \\ \\ / / _` | '_ \\ / _ \\\n" +
	"| |__|  __/ (__| |_| |\\ V / (_| | | | |  __/\n" +
	"|_____\\___|\\___|\\__|_| \\_/ \\__,_|_| |_|\\___|"

// StartupMessage is assembled before accepting requests. It contains only the
// validated public origin, listener details and non-sensitive setup guidance.
func (s *Server) StartupMessage(addr *net.TCPAddr, terminal, color bool) string {
	docker := s.dir != ""
	if !docker && !terminal && !addr.IP.IsUnspecified() {
		// Native launchers discover the ephemeral port on the first stdout line.
		return fmt.Sprintf("Lectivane %s · http://%s\n", s.cfg.Version, addr)
	}
	paint := func(code, text string) string {
		if !color {
			return text
		}
		return "\x1b[" + code + "m" + text + "\x1b[0m"
	}
	var b strings.Builder
	orange := "38;5;209"
	fmt.Fprintln(&b, paint(orange, wordmark))
	b.WriteString("Your books, together on your own server.\n\n")
	row := func(label, value string) { fmt.Fprintf(&b, "%-16s%s\n", label, value) }
	row("Version", s.cfg.Version)
	setup := s.active.Load() == nil
	if setup {
		row("Status", paint(orange, "Setup required"))
	} else {
		row("Status", paint("38;5;79", "Server started"))
	}
	switch {
	case s.cfg.Defaults.publicURL != "":
		row("Open", paint("38;5;117", s.cfg.Defaults.publicURL))
	case docker:
		row("Internal port", fmt.Sprintf("%d / TCP", addr.Port))
	case addr.IP.IsUnspecified():
		row("Listening port", fmt.Sprintf("%d / TCP", addr.Port))
	default:
		row("Open", paint("38;5;117", "http://"+addr.String()))
	}
	if setup {
		b.WriteString("\nChoose SQLite or PostgreSQL in the setup wizard.\n")
		if s.generated {
			b.WriteString("Read the setup code in /config/setup-code.\n")
		} else {
			b.WriteString("Use the code you set in SETUP_TOKEN.\n")
		}
	}
	b.WriteString("\nThank you for choosing Lectivane. Happy reading!\n")
	return b.String()
}

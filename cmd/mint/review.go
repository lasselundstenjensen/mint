package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"

	"github.com/rs/zerolog"

	"github.com/lasselundstenjensen/mint/internal/api"
	"github.com/lasselundstenjensen/mint/internal/server"
)

// review serves the review UI and opens it in the browser, until Ctrl-C
// or ctx ends (R-CLI-09).
func review(ctx context.Context, svc *api.Service, c *common, out io.Writer) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	srv, err := server.Listen(svc)
	if err != nil {
		return fmt.Errorf("cannot start the review UI: %w", err)
	}
	address := srv.URL()
	if err := emit(out, c, map[string]string{"url": address}, func(w io.Writer) {
		fmt.Fprintf(w, "Review UI: %s\nPress Ctrl-C to stop.\n", address)
	}); err != nil {
		return err
	}
	if err := openBrowser(address); err != nil {
		// The address is printed, so the user can still open it.
		zerolog.Ctx(ctx).Warn().Err(err).Msg("could not open the browser")
	}
	return srv.Serve(ctx)
}

// openBrowser opens address in the user's browser; tests replace it.
var openBrowser = func(address string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", address)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", address)
	default:
		cmd = exec.Command("xdg-open", address)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // some openers run as long as the browser does
	return nil
}

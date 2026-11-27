package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"

	"golang.org/x/oauth2"

	"superduper/internal/gcal"
	"superduper/internal/model"
)

// runSetup runs the one-time OAuth flow on a 127.0.0.1 loopback redirect,
// creates the dedicated mirror calendar, and prints the values to store as
// repo secrets in the data repo.
func runSetup(ctx context.Context, clientID, clientSecret string, stdout, stderr io.Writer) error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer ln.Close()
	redirect := fmt.Sprintf("http://%s/", ln.Addr())
	cfg := gcal.OAuthConfig(clientID, clientSecret, redirect)

	stateBytes := make([]byte, 16)
	if _, err := rand.Read(stateBytes); err != nil {
		return err
	}
	state := hex.EncodeToString(stateBytes)

	type outcome struct {
		code string
		err  error
	}
	got := make(chan outcome, 1)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case q.Get("state") != state:
			http.Error(w, "state mismatch", http.StatusBadRequest)
			return
		case q.Get("error") != "":
			fmt.Fprintln(w, "Authorization failed; see the terminal.")
			got <- outcome{err: errors.New("authorization denied: " + q.Get("error"))}
		default:
			fmt.Fprintln(w, "Done. You can close this tab and return to the terminal.")
			got <- outcome{code: q.Get("code")}
		}
	})}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	url := cfg.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.ApprovalForce)
	fmt.Fprintf(stderr, "Open this URL in your browser and approve access:\n\n%s\n\n", url)

	var res outcome
	select {
	case res = <-got:
	case <-ctx.Done():
		return ctx.Err()
	}
	if res.err != nil {
		return res.err
	}
	tok, err := cfg.Exchange(ctx, res.code)
	if err != nil {
		return fmt.Errorf("exchange code: %w", err)
	}
	if tok.RefreshToken == "" {
		return errors.New("Google returned no refresh token; remove the app's access at myaccount.google.com/permissions and retry")
	}
	calID, err := gcal.CreateMirrorCalendar(ctx, cfg.Client(ctx, tok), model.DefaultTZ)
	if err != nil {
		return err
	}
	fmt.Fprintln(stderr, "Add these as repository secrets in the data repo:")
	fmt.Fprintf(stdout, "GOOGLE_CLIENT_ID=%s\nGOOGLE_CLIENT_SECRET=%s\nGOOGLE_REFRESH_TOKEN=%s\nMIRROR_CALENDAR_ID=%s\n",
		clientID, clientSecret, tok.RefreshToken, calID)
	return nil
}

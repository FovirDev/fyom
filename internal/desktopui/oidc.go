package desktopui

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

// Native OIDC sign-in: the desktop opens the IdP authorize URL in
// the system browser with a loopback redirect URI (RFC 8252). A
// one-shot listener on 127.0.0.1 receives the code/state, then the
// backend exchanges them (PKCE verifier and nonce never leave the
// server). The listener exists only for the duration of the flow.

func (a *App) cleanupOIDC() {
	if a.oidcTimeoutStop != nil {
		a.oidcTimeoutStop()
		a.oidcTimeoutStop = nil
	}
	if a.oidcServer != nil && a.oidcCloseOnce != nil {
		once := a.oidcCloseOnce
		srv := a.oidcServer
		once.Do(func() { _ = srv.Close() })
	}
}

func (a *App) failOIDC(errText *ui.Signal[string]) {
	a.cleanupOIDC()
	a.oidcWaiting.Set(false)
	errText.Set(a.T("auth.oidcFailed"))
}

func (a *App) startOIDC(errText *ui.Signal[string]) {
	if a.oidcWaiting.Peek() {
		return
	}
	errText.Set("")
	a.oidcWaiting.Set(true)
	ctx := ui.Current()
	post := ctx.Post

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		a.failOIDC(errText)
		return
	}
	redirectURI := "http://" + ln.Addr().String() + "/callback"

	mux := http.NewServeMux()
	srv := &http.Server{Handler: mux}
	a.oidcServer = srv
	a.oidcCloseOnce = &sync.Once{}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		code := q.Get("code")
		state := q.Get("state")
		providerErr := q.Get("error")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if providerErr != "" || code == "" {
			_, _ = fmt.Fprintln(w, "fyom sign-in was cancelled or failed. You can close this window.")
		} else {
			_, _ = fmt.Fprintln(w, "fyom sign-in complete. You can close this window.")
		}
		post(func() { a.handleOIDCRedirect(code, state, providerErr, errText) })
	})
	go func() { _ = srv.Serve(ln) }()

	a.mutate(func() error {
		resp, err := a.api.NativeOIDCStart(context.Background(), redirectURI)
		a.oidcStart = resp
		return err
	}, func(err error) {
		if err != nil || a.oidcStart == nil {
			a.failOIDC(errText)
			return
		}
		a.oidcState = a.oidcStart.State
		a.oidcTimeoutStop = ctx.After(5*time.Minute, func() {
			a.cleanupOIDC()
			a.oidcWaiting.Set(false)
			errText.Set(a.T("auth.oidcTimeout"))
		})
		ctx.OpenURL(a.oidcStart.AuthURL)
	})
}

func (a *App) handleOIDCRedirect(code, state, providerErr string, errText *ui.Signal[string]) {
	a.cleanupOIDC()
	if providerErr != "" || code == "" || state != a.oidcState {
		a.oidcWaiting.Set(false)
		errText.Set(a.T("auth.oidcFailed"))
		return
	}
	var data *client.LoginData
	a.mutate(func() error {
		var err error
		data, err = a.api.NativeOIDCExchange(context.Background(), code, state)
		return err
	}, func(err error) {
		a.oidcWaiting.Set(false)
		if err != nil {
			errText.Set(a.T("auth.oidcFailed"))
			return
		}
		a.onLogin(data)
	})
}

func (a *App) cancelOIDC() {
	a.cleanupOIDC()
	a.oidcWaiting.Set(false)
}

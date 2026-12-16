package desktopui

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/fyom/fyom/internal/client"
)

type fakeAPI struct {
	API
	token         string
	settingsSaved map[string]string
	createdLib    *client.LibraryInput
	permSet       *client.PermissionUpdate
	guestEnabled  bool
	guestOK       bool
	audioPref     string
	subtitlePref  string
	extPlayID     string
	oidcEnabled   bool
	oidcRedirect  string
}

func (f *fakeAPI) SetToken(t string) { f.token = t }
func (f *fakeAPI) Logout()           { f.token = "" }

func (f *fakeAPI) SystemStatus(context.Context) (*client.SystemStatus, error) {
	return &client.SystemStatus{
		Initialized: true, AllowRegistration: true, GuestEnabled: f.guestEnabled, DefaultLocale: "en",
		SupportedLocales: []string{"en", "zh", "ja"},
	}, nil
}

func (f *fakeAPI) Me(context.Context) (*client.User, error) {
	if f.guestOK {
		return &client.User{ID: "guest", Username: "guest", Role: "guest"}, nil
	}
	return nil, &client.APIError{Status: 401, Code: "guest_disabled", Message: "guest disabled"}
}

func (f *fakeAPI) OIDCConfig(context.Context) (*client.OIDCConfig, error) {
	return &client.OIDCConfig{Enabled: f.oidcEnabled, DisplayName: "SSO"}, nil
}
func (f *fakeAPI) NativeOIDCStart(_ context.Context, redirectURI string) (*client.NativeOIDCStart, error) {
	f.oidcRedirect = redirectURI
	return &client.NativeOIDCStart{AuthURL: "https://idp.example/authorize", State: "test-state", ExpiresIn: 300}, nil
}
func (f *fakeAPI) NativeOIDCExchange(_ context.Context, code, state string) (*client.LoginData, error) {
	if code != "abc" || state != "test-state" {
		return nil, &client.APIError{Status: 401, Code: "unauthorized"}
	}
	f.token = "tok-oidc"
	return &client.LoginData{
		AccessToken: "tok-oidc", TokenType: "Bearer",
		User: &client.User{ID: "u1", Username: "alice", Role: "user"},
	}, nil
}

func fakeItems() []client.MediaItem {
	return []client.MediaItem{
		{ID: "m1", Type: "movie", Title: "Film One", Year: new(2024), PosterURL: new("/poster/m1"), UserStatus: "watching"},
		{ID: "m2", Type: "show", Title: "Series Two", Year: new(2023)},
	}
}

func (f *fakeAPI) Login(_ context.Context, username, password string) (*client.LoginData, error) {
	if username == "alice" && password == "secret" {
		f.token = "tok-1"
		return &client.LoginData{
			AccessToken: "tok-1", TokenType: "Bearer",
			User: &client.User{ID: "u1", Username: "alice", Role: "user"},
		}, nil
	}
	if username == "admin" && password == "secret1" {
		f.token = "tok-admin"
		return &client.LoginData{
			AccessToken: "tok-admin", TokenType: "Bearer",
			User: &client.User{ID: "u0", Username: "admin", Role: "admin"},
		}, nil
	}
	return nil, &client.APIError{Status: 401, Code: "invalid_credentials", Message: "bad credentials"}
}

func (f *fakeAPI) Register(ctx context.Context, username, password string) (*client.LoginData, error) {
	return f.Login(ctx, username, password)
}

func (f *fakeAPI) ListMedia(_ context.Context, p client.ListParams) (*client.MediaList, error) {
	return &client.MediaList{Items: fakeItems(), Total: 2, Page: p.Page, PageSize: libraryPageSize}, nil
}

func (f *fakeAPI) Genres(context.Context, client.ListParams) ([]string, error) {
	return []string{"Drama"}, nil
}

func (f *fakeAPI) ContinueWatching(context.Context) ([]client.MediaItem, error) {
	items := fakeItems()
	items[0].Position = 30
	items[0].Duration = new(600)
	return items[:1], nil
}

func (f *fakeAPI) MediaDetail(_ context.Context, id string) (*client.MediaItem, error) {
	if id == "ep1" || id == "ep2" {
		ep := 1
		if id == "ep2" {
			ep = 2
		}
		return &client.MediaItem{
			ID: id, Type: "episode", Title: "Episode " + string(rune('0'+ep)),
			ParentID: "show1", Season: new(1), Episode: new(ep),
		}, nil
	}
	if id == "show1" {
		return &client.MediaItem{ID: "show1", Type: "show", Title: "Series One", Year: new(2023)}, nil
	}
	for _, m := range fakeItems() {
		if m.ID == id {
			m.Overview = "A film about things."
			m.Genres = []string{"Drama"}
			m.Versions = []client.MediaVersion{{ID: "m1", Label: "1080p", IsDefault: true}}
			return &m, nil
		}
	}
	return nil, &client.APIError{Status: 404, Code: "resource_not_found"}
}

func (f *fakeAPI) GetProgress(context.Context, string) (*client.Progress, error) {
	return &client.Progress{Position: 30, Duration: 600}, nil
}

func (f *fakeAPI) ExternalPlayers(context.Context) ([]client.ExternalPlayer, error) {
	return []client.ExternalPlayer{{ID: "mpv", Found: true}}, nil
}

func (f *fakeAPI) Episodes(_ context.Context, showID string) ([]client.MediaItem, error) {
	if showID != "show1" {
		return nil, nil
	}
	return []client.MediaItem{
		{ID: "ep1", Type: "episode", Title: "Episode 1", Season: new(1), Episode: new(1)},
		{ID: "ep2", Type: "episode", Title: "Episode 2", Season: new(1), Episode: new(2)},
	}, nil
}
func (f *fakeAPI) Libraries(context.Context) ([]client.Library, error)        { return nil, nil }
func (f *fakeAPI) SetStatus(context.Context, string, string) error            { return nil }
func (f *fakeAPI) SetProgress(context.Context, string, client.Progress) error { return nil }
func (f *fakeAPI) GetProgress2(context.Context, string) (*client.Progress, error) {
	return &client.Progress{}, nil
}
func (f *fakeAPI) MarkPlayed(context.Context, string) error { return nil }
func (f *fakeAPI) ExternalPlay(_ context.Context, id, _ string) (*client.ExternalPlayResult, error) {
	f.extPlayID = id
	return &client.ExternalPlayResult{Launched: true, Player: "mpv"}, nil
}
func (f *fakeAPI) ChangePassword(context.Context, string, string) error { return nil }
func (f *fakeAPI) UpdatePreferences(_ context.Context, lang, audioLangs, subtitleLangs string) (*client.User, error) {
	f.audioPref = audioLangs
	f.subtitlePref = subtitleLangs
	return &client.User{ID: "u1", Username: "alice", Role: "user", PreferredLanguage: lang, PreferredAudioLangs: audioLangs, PreferredSubtitleLangs: subtitleLangs}, nil
}
func (f *fakeAPI) FetchBytes(context.Context, string) ([]byte, error) {
	return nil, &client.APIError{Status: 404, Message: "no poster in test"}
}

func (f *fakeAPI) AdminStats(context.Context) (*client.AdminStats, error) {
	st := &client.AdminStats{Storage: map[string]int{}}
	st.Library.TotalItems = 2
	st.Library.Movies = 1
	st.Library.Shows = 1
	st.Providers.Total = 1
	st.Providers.Enabled = 1
	st.Users.Total = 2
	st.Users.Admins = 1
	st.Imports.Total = 1
	st.Imports.Done = 1
	return st, nil
}
func (f *fakeAPI) AdminImportJobs(context.Context, int, int) (*client.ImportJobList, error) {
	return &client.ImportJobList{Items: []client.ImportJob{{ID: "j1", Status: "done", SourcePath: "/media/movies", DoneItems: 2, TotalItems: 2}}, Total: 1}, nil
}
func (f *fakeAPI) AdminSettings(context.Context) (map[string]string, error) {
	return map[string]string{"allow_registration": "true", "default_locale": "en", "guest_enabled": "false", "oidc_enabled": "false"}, nil
}
func (f *fakeAPI) UpdateAdminSettings(_ context.Context, values map[string]string) error {
	f.settingsSaved = values
	return nil
}
func (f *fakeAPI) AdminLibraries(context.Context) ([]client.AdminLibrary, error) {
	return []client.AdminLibrary{{Library: client.Library{ID: "l1", Name: "Movies", Type: "movie", ProviderID: "local", SourcePath: "/media/movies", ItemCount: 1}, MissingCount: 0}}, nil
}
func (f *fakeAPI) AdminCreateLibrary(_ context.Context, in client.LibraryInput) (*client.AdminLibrary, error) {
	f.createdLib = &in
	return &client.AdminLibrary{Library: client.Library{ID: "l2", Name: in.Name}}, nil
}
func (f *fakeAPI) AdminUpdateLibrary(context.Context, string, map[string]string) (*client.AdminLibrary, error) {
	return &client.AdminLibrary{}, nil
}
func (f *fakeAPI) AdminDeleteLibrary(context.Context, string) error       { return nil }
func (f *fakeAPI) AdminDeleteLibraryItems(context.Context, string) error  { return nil }
func (f *fakeAPI) AdminCheckMissing(context.Context, string) (int, error) { return 0, nil }
func (f *fakeAPI) TriggerImport(context.Context, string, string, string) (*client.ImportResponse, error) {
	return &client.ImportResponse{JobID: "j1", Status: "queued"}, nil
}
func (f *fakeAPI) GetJob(context.Context, string) (*client.ImportJob, error) {
	return &client.ImportJob{ID: "j1", Status: "done", DoneItems: 2, TotalItems: 2}, nil
}
func (f *fakeAPI) AdminProviders(context.Context) ([]client.Provider, error) {
	return []client.Provider{{ID: "local", Type: "local", DisplayName: "Local disk", Config: "{}", Enabled: true, ConfigValid: true}}, nil
}
func (f *fakeAPI) AdminCreateProvider(context.Context, string, string, string, map[string]any, bool) (*client.Provider, error) {
	return &client.Provider{}, nil
}
func (f *fakeAPI) AdminUpdateProvider(context.Context, string, *string, map[string]any, *bool) (*client.Provider, error) {
	return &client.Provider{}, nil
}
func (f *fakeAPI) AdminDeleteProvider(context.Context, string) error { return nil }
func (f *fakeAPI) AdminMedia(_ context.Context, p client.AdminMediaParams) (*client.AdminMediaList, error) {
	items := []client.AdminMediaItem{
		{ID: "m1", Type: "movie", Title: "Film One", Year: 2024, LibraryID: "l1"},
		{ID: "m2", Type: "show", Title: "Series Two", Year: 2023, LibraryID: "l1",
			Episodes: []client.AdminMediaItem{{ID: "e1", Type: "episode", Title: "Pilot", Season: new(1), Episode: new(1)}}},
	}
	return &client.AdminMediaList{Items: items, Total: 2, Page: p.Page, Limit: 30, TotalPages: 1}, nil
}
func (f *fakeAPI) AdminDeleteMedia(context.Context, string) error { return nil }
func (f *fakeAPI) AdminMissing(context.Context, int, int, string) (*client.MissingList, error) {
	return &client.MissingList{Items: nil, Total: 0, Page: 1, Limit: 100}, nil
}
func (f *fakeAPI) AdminDeleteMissing(context.Context, string) error { return nil }
func (f *fakeAPI) AdminPermissions(context.Context) ([]client.PermissionEntry, error) {
	return []client.PermissionEntry{
		{UserID: "u1", Username: "alice", Role: "user", LibraryID: "l1", LibraryName: "Movies", CanView: false},
		{UserID: "u0", Username: "admin", Role: "admin", LibraryID: "l1", LibraryName: "Movies", CanView: false},
	}, nil
}
func (f *fakeAPI) AdminSetPermission(_ context.Context, userID, libraryID string, canView bool) error {
	f.permSet = &client.PermissionUpdate{UserID: userID, LibraryID: libraryID, CanView: canView}
	return nil
}
func (f *fakeAPI) AdminSetPermissionsBatch(context.Context, []client.PermissionUpdate) error {
	return nil
}

type fakeResolver struct {
	src  string
	err  error
	subs []client.SubtitleFile
}

func (f fakeResolver) ResolvePlaybackSource(context.Context, string) (string, error) {
	return f.src, f.err
}

func (f fakeResolver) ResolveSubtitleFiles(context.Context, string) ([]client.SubtitleFile, error) {
	return f.subs, nil
}

func TestPlayerEmbeddedUnavailableFallsBackToExternal(t *testing.T) {
	app := newTestApp()
	app.SetPlaybackResolver(fakeResolver{err: errors.New("boom")})
	tt := ui.NewTester(app.View, 1000, 760)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/play/m1")
	waitForText(t, tt, "Open external player")
	waitForText(t, tt, "The built-in player is unavailable for this item. Open it in your external player instead.")
}

func waitForText(t *testing.T, tt *ui.Tester, want string) {
	t.Helper()
	for i := 0; i != 200; i++ {
		if tt.HasText(want) {
			return
		}
		tt.Frame()
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for text %q; texts=%q", want, tt.Texts())
}

func newTestApp() *App {
	return NewApp(&fakeAPI{}, &MemoryTokenStore{})
}

func TestLoginRejectsBadCredentials(t *testing.T) {
	app := newTestApp()
	tt := ui.NewTester(app.View, 900, 700)
	waitForText(t, tt, "Sign in")
	if err := tt.Focus("Username"); err != nil {
		t.Fatal(err)
	}
	tt.Type("alice")
	if err := tt.Focus("Password"); err != nil {
		t.Fatal(err)
	}
	tt.Type("wrong-password")
	if err := tt.Click("Sign in"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "Incorrect username or password.")
	if app.User() != nil {
		t.Fatalf("user must stay anonymous, got %+v", app.User())
	}
}

func TestLoginFlowShowsDashboardAndDetail(t *testing.T) {
	app := newTestApp()
	tt := ui.NewTester(app.View, 1000, 760)
	waitForText(t, tt, "Sign in")
	if err := tt.Focus("Username"); err != nil {
		t.Fatal(err)
	}
	tt.Type("alice")
	if err := tt.Focus("Password"); err != nil {
		t.Fatal(err)
	}
	tt.Type("secret")
	if err := tt.Click("Sign in"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "Continue watching")
	if app.User() == nil || app.User().Username != "alice" {
		t.Fatalf("expected alice signed in, got %+v", app.User())
	}
	waitForText(t, tt, "Film One")
	if err := tt.Click("Continue Film One"); err != nil {
		t.Fatalf("continue button: %v (texts=%q)", err, tt.Texts())
	}
	waitForText(t, tt, "A film about things.")
	waitForText(t, tt, "Play with external player")
	if err := tt.Click("Play"); err != nil {
		t.Fatalf("click primary Play: %v texts=%q", err, tt.Texts())
	}
	// No resolver in this test harness: the embedded player is
	// unavailable and its page falls back to the external player.
	waitForText(t, tt, "Open external player")
}

func loginAs(t *testing.T, tt *ui.Tester, username, password string) {
	t.Helper()
	waitForText(t, tt, "Sign in")
	if err := tt.Focus("Username"); err != nil {
		t.Fatal(err)
	}
	tt.Type(username)
	if err := tt.Focus("Password"); err != nil {
		t.Fatal(err)
	}
	tt.Type(password)
	if err := tt.Click("Sign in"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "Continue watching")
}

func waitFor(t *testing.T, tt *ui.Tester, what string, cond func() bool) {
	t.Helper()
	for i := 0; i != 200; i++ {
		if cond() {
			return
		}
		tt.Frame()
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s; texts=%q", what, tt.Texts())
}

func clickWithScroll(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	for _, dy := range []float32{0, -800, 800, -1600, 1600, -2400} {
		if dy != 0 {
			tt.Scroll(ui.Point{X: 600, Y: 500}, 0, dy)
			tt.Frame()
		}
		if err := tt.Click(label); err == nil {
			return
		}
	}
	t.Fatalf("could not click %q after scrolling; texts=%q", label, tt.Texts())
}

func TestAdminSettingsSaveAndGuard(t *testing.T) {
	fake := &fakeAPI{}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1100, 1600)
	loginAs(t, tt, "admin", "secret1")
	waitForText(t, tt, "Administration")

	app.router.Push("/admin/settings")
	waitForText(t, tt, "Allow registration")
	if err := tt.Click("Allow registration"); err != nil {
		t.Fatalf("toggle allow registration: %v texts=%q", err, tt.Texts())
	}
	clickWithScroll(t, tt, "Save settings")
	waitFor(t, tt, "settings saved with allow_registration=false", func() bool {
		return fake.settingsSaved != nil && fake.settingsSaved["allow_registration"] == "false"
	})

	app.router.Push("/admin/system")
	waitForText(t, tt, "Library items")
	waitForText(t, tt, "/media/movies")

	app.router.Push("/admin/libraries")
	waitForText(t, tt, "New library")
	if err := tt.Focus("Library name"); err != nil {
		t.Fatalf("focus library name: %v texts=%q", err, tt.Texts())
	}
	tt.Type("New Lib")
	if err := tt.Focus("Source path"); err != nil {
		t.Fatalf("focus source path: %v texts=%q", err, tt.Texts())
	}
	tt.Type("/media/new")
	clickWithScroll(t, tt, "Submit library")
	waitFor(t, tt, "library created", func() bool {
		return fake.createdLib != nil && fake.createdLib.Name == "New Lib" && fake.createdLib.SourcePath == "/media/new"
	})

	app.router.Push("/admin/permissions")
	waitForText(t, tt, "alice")
	clickWithScroll(t, tt, "Movies")
	waitFor(t, tt, "permission update sent", func() bool {
		return fake.permSet != nil && fake.permSet.CanView && fake.permSet.LibraryID == "l1"
	})

	app.router.Push("/admin/missing")
	waitForText(t, tt, "No missing items.")

	app.router.Push("/admin/providers")
	waitForText(t, tt, "Local disk")

	app.router.Push("/admin/media")
	waitForText(t, tt, "Film One")
}

func TestAdminGuardBlocksNonAdmin(t *testing.T) {
	app := newTestApp()
	tt := ui.NewTester(app.View, 1000, 760)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/admin/settings")
	waitForText(t, tt, "Administrator privileges are required.")
}

func TestNativeOIDCLoginFlow(t *testing.T) {
	fake := &fakeAPI{oidcEnabled: true}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 900, 760)
	waitForText(t, tt, "Continue with SSO")
	if err := tt.Click("SSO sign in"); err != nil {
		t.Fatalf("click SSO: %v texts=%q", err, tt.Texts())
	}
	waitForText(t, tt, "Waiting for the browser to finish sign-in…")
	waitFor(t, tt, "loopback start called", func() bool { return fake.oidcRedirect != "" })

	callback, err := url.Parse(fake.oidcRedirect)
	if err != nil {
		t.Fatal(err)
	}
	q := callback.Query()
	q.Set("code", "abc")
	q.Set("state", "test-state")
	callback.RawQuery = q.Encode()
	resp, err := http.Get(callback.String())
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	waitForText(t, tt, "Continue watching")
	if app.User() == nil || app.User().Username != "alice" {
		t.Fatalf("expected alice signed in via OIDC, got %+v", app.User())
	}
}

func TestGuestBrowseFromLogin(t *testing.T) {
	fake := &fakeAPI{guestEnabled: true}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 900, 700)
	waitForText(t, tt, "Continue as guest")
	fake.guestOK = true
	if err := tt.Click("Continue as guest"); err != nil {
		t.Fatalf("continue as guest: %v texts=%q", err, tt.Texts())
	}
	waitForText(t, tt, "Continue watching")
	if app.User() == nil || !app.User().IsGuest() {
		t.Fatalf("expected guest user, got %+v", app.User())
	}
}

func TestGuestButtonHiddenWhenDisabled(t *testing.T) {
	app := newTestApp()
	tt := ui.NewTester(app.View, 900, 700)
	waitForText(t, tt, "Sign in")
	for i := 0; i != 30; i++ {
		tt.Frame()
	}
	if tt.HasText("Continue as guest") {
		t.Fatalf("guest button must be hidden when guest browsing is disabled; texts=%q", tt.Texts())
	}
}

func TestProfileAudioLangsSave(t *testing.T) {
	fake := &fakeAPI{}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1000, 800)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/profile")
	waitForText(t, tt, "Preferred audio languages")
	if err := tt.Focus("Preferred audio languages"); err != nil {
		t.Fatalf("focus audio langs: %v texts=%q", err, tt.Texts())
	}
	tt.Type("ja, en")
	if err := tt.Focus("Preferred subtitle languages"); err != nil {
		t.Fatalf("focus subtitle langs: %v texts=%q", err, tt.Texts())
	}
	tt.Type("zh, ja")
	clickWithScroll(t, tt, "Save language")
	waitFor(t, tt, "track prefs saved", func() bool { return fake.audioPref == "ja, en" && fake.subtitlePref == "zh, ja" })
}

func TestShowDetailExternalPlayResolvesEpisode(t *testing.T) {
	fake := &fakeAPI{}
	app := NewApp(fake, &MemoryTokenStore{})
	tt := ui.NewTester(app.View, 1100, 800)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/media/show1")
	waitForText(t, tt, "Play with external player")
	clickWithScroll(t, tt, "Play with external player")
	waitFor(t, tt, "external play targets first episode", func() bool { return fake.extPlayID == "ep1" })
}

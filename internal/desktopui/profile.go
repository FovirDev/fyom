package desktopui

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func localeName(code string) string {
	switch code {
	case "zh":
		return "中文"
	case "ja":
		return "日本語"
	case "en":
		return "English"
	}
	return code
}

func (a *App) profilePage() {
	user := a.user.Get()
	ui.ScrollView().Style(pagePad).Children(func() {
		ui.Column().Style(s.Gap(14), s.MaxWidth(520)).Children(func() {
			ui.Text(func() string { return a.T("profile.title") }).Style(titleStyle)
			if user != nil {
				ui.Row().Style(s.Gap(10)).Children(func() {
					ui.Text(func() string { return a.T("profile.username") }).Style(fieldLbl)
					ui.Text(user.Username).Style(s.FontWeight(s.Bold))
				})
				ui.Row().Style(s.Gap(10)).Children(func() {
					ui.Text(func() string { return a.T("profile.role") }).Style(fieldLbl)
					ui.Text(user.Role)
				})
				if user.IsGuest() {
					ui.Text(func() string { return a.T("profile.guestNote") }).Style(muted)
				}
			}
			lang := ui.NewSignal(a.locale.Peek())
			langErr := ui.NewSignal("")
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(func() string { return a.T("profile.language") }).Style(fieldLbl)
				ui.SelectNamed(lang, SupportedLocales, localeName).Label("Language").Style(s.Width(180))
				ui.Button(func() string { return a.T("common.save") }).Label("Save language").
					OnClick(func() {
						want := lang.Peek()
						a.mutate(func() error {
							updated, err := a.api.UpdatePreferences(context.Background(), want)
							if err == nil && updated != nil {
								a.pendingUser = updated
							}
							return err
						}, func(err error) {
							if err != nil {
								langErr.Set(a.errText(err))
								return
							}
							langErr.Set("")
							if a.pendingUser != nil {
								a.user.Set(a.pendingUser)
							}
							a.locale.Set(want)
							a.toast(a.T("common.saved"))
						})
					})
			})
			ui.Text(langErr).Style(errorStyle)
			if user != nil && !user.IsGuest() {
				a.passwordSection()
			}
			ui.Button(func() string { return a.T("nav.logout") }).Label("Log out").
				OnClick(func() { a.logout() })
		})
	})
}

func (a *App) passwordSection() {
	oldPw := ui.NewSignal("")
	newPw := ui.NewSignal("")
	confirm := ui.NewSignal("")
	errText := ui.NewSignal("")
	busy := ui.NewSignal(false)
	submit := func() {
		if busy.Peek() {
			return
		}
		if strings.TrimSpace(oldPw.Peek()) == "" {
			errText.Set(a.T("auth.passwordRequired"))
			return
		}
		if atLeast(len(newPw.Peek()), 6) {
			// valid length
		} else {
			errText.Set(a.T("auth.passwordShort"))
			return
		}
		if newPw.Peek() != confirm.Peek() {
			errText.Set(a.T("auth.confirmMismatch"))
			return
		}
		errText.Set("")
		busy.Set(true)
		a.mutate(func() error {
			return a.api.ChangePassword(context.Background(), oldPw.Peek(), newPw.Peek())
		}, func(err error) {
			busy.Set(false)
			if err != nil {
				errText.Set(a.errText(err))
				return
			}
			oldPw.Set("")
			newPw.Set("")
			confirm.Set("")
			a.toast(a.T("profile.passwordChanged"))
		})
	}
	ui.Text(func() string { return a.T("profile.changePassword") }).Style(sectionStyle)
	ui.TextInput(oldPw).Password(true).OnSubmit(submit).Label("Current password")
	ui.TextInput(newPw).Password(true).OnSubmit(submit).Label("New password")
	ui.TextInput(confirm).Password(true).OnSubmit(submit).Label("Confirm new password")
	ui.Text(errText).Style(errorStyle)
	ui.PrimaryButton(func() string {
		if busy.Get() {
			return a.T("common.saving")
		}
		return a.T("profile.changePassword")
	}).Disabled(busy.Get).OnClick(submit)
}

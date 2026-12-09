package main

// The Dictionary page's term dialog, and saving and deleting a term
// (dictionary_page.go).

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/dict"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/store"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// termEdit is the term dialog's fields: a new term when id is "".
type termEdit struct {
	id            string
	term, aliases string
	note          string
	enabled       bool
	err           string
	saving        bool
	createdAt     time.Time
	original      string
	// category and group are the term's ids ("": the default category,
	// every app).
	category, group string
}

// openTerm opens the term dialog on term (a new one without an id).
func (a *app) openTerm(term store.Term) {
	d := &a.dv
	d.editOpen = true
	d.edit = termEdit{id: term.ID, term: term.Term, aliases: strings.Join(term.Aliases, ", "), note: term.Note,
		enabled: term.Enabled, createdAt: term.CreatedAt, original: term.Term, category: term.Category, group: term.Group}
	a.bump()
}

// choice is a select's options and the ids behind them: labels made
// unique.
type choice struct {
	labels []string
	ids    []string
}

func (ch *choice) add(id, label string) {
	l := label
	for n := 2; slices.Contains(ch.labels, l); n++ {
		l = fmt.Sprintf("%s (%d)", label, n)
	}
	ch.labels, ch.ids = append(ch.labels, l), append(ch.ids, id)
}

// pick shows a select of ch bound to the id *id (an unknown id shows the
// first option).
func (ch *choice) pick(key, label string, id *string) {
	c := ui.Current()
	t := curTheme(c)
	i := max(slices.Index(ch.ids, *id), 0)
	selSig := ui.NewSignal(ch.labels[i])
	ui.Select(selSig, ch.labels).Key(key).Label(label).Style(s.Width(px(t, 260))).OnChange(func() {
		*id = ch.ids[max(slices.Index(ch.labels, selSig.Peek()), 0)]
	})
}

func (a *app) termDialog() {
	c := ui.Current()
	t := curTheme(c)
	d := &a.dv
	if !d.editOpen {
		return
	}
	e := &d.edit
	title := i18n.T("Add term")
	if e.id != "" {
		title = i18n.T("Edit term")
	}
	openSig := bindSig(a, &d.editOpen)
	termSig := bindSig(a, &e.term)
	aliasesSig := bindSig(a, &e.aliases)
	noteSig := bindSig(a, &e.note)
	enabledSig := bindSig(a, &e.enabled)
	syncFields := func() {
		e.term = termSig.Peek()
		e.aliases = aliasesSig.Peek()
		e.note = noteSig.Peek()
		e.enabled = enabledSig.Peek()
	}
	dialogFrame("term-dlg", openSig, title, "", 460, func() {
		fieldInfo(i18n.T("Term"), "", func() {
			ui.TextInput(termSig).Placeholder("VoxtMini").OnSubmit(func() {
				syncFields()
				a.submitTerm()
			}).OnChange(func() {
				e.term = termSig.Peek()
				if e.err != "" {
					e.err = ""
					a.bump()
				}
			}).Key("term-term").Label(i18n.T("Term as written")).AutoFocus()
		})
		fieldInfo(i18n.T("Aliases"), i18n.T("Misrecognitions to replace, separated by commas: Vox Tunew, 沃克斯牛."), func() {
			ui.TextInput(aliasesSig).Placeholder(i18n.T("Vox Tunew, 沃克斯牛")).OnChange(func() {
				e.aliases = aliasesSig.Peek()
			}).Key("term-aliases").Label(i18n.T("Aliases of the term"))
		})
		fieldInfo(i18n.T("Note"), i18n.T("For you only: it is sent nowhere."), func() {
			ui.TextArea(noteSig).OnChange(func() {
				e.note = noteSig.Peek()
			}).Key("term-note").Label(i18n.T("Note on the term")).Style(s.MinHeight(px(t, 56)))
		})
		if len(d.cats) > 0 {
			var ch choice
			ch.add("", i18n.T("Default"))
			for _, cat := range d.cats {
				ch.add(cat.ID, cat.Name)
			}
			fieldInfo(i18n.T("Category"), "", func() { ch.pick("term-cat", i18n.T("Category of the term"), &e.category) })
		}
		if groups := a.aeRules.Groups; len(groups) > 0 {
			var ch choice
			ch.add("", i18n.T("All apps"))
			for _, g := range groups {
				ch.add(g.ID, g.Name)
			}
			fieldInfo(i18n.T("Used in"), i18n.T("A group's term applies only in that group's apps."), func() {
				ch.pick("term-group", i18n.T("Where the term is used"), &e.group)
			})
		}
		ui.Checkbox(enabledSig, i18n.T("Use this term")).Key("term-enabled").OnChange(func() {
			e.enabled = enabledSig.Peek()
		})
		if e.err != "" {
			warnLine(e.err)
		}
	}, func() {
		if e.id != "" {
			ghostButton(i18n.T("Delete")).Key("term-del").OnClick(func() {
				d.editOpen = false
				openSig.Set(false)
				a.deleteTerm(store.Term{ID: e.id, Term: e.original})
			})
		}
		ui.Spacer()
		ui.Button(i18n.T("Cancel")).Key("term-cancel").OnClick(func() {
			d.editOpen = false
			openSig.Set(false)
			a.bump()
		})
		primaryButton(i18n.T("Save")).Key("term-save").Disabled(e.saving).OnClick(func() {
			syncFields()
			a.submitTerm()
		})
	})
}

// submitTerm checks and saves the dialog's term.
func (a *app) submitTerm() {
	e := &a.dv.edit
	term := dict.Clean(store.Term{ID: e.id, Term: e.term, Aliases: dict.SplitAliases(e.aliases), Note: e.note, Enabled: e.enabled, CreatedAt: e.createdAt,
		Category: e.category, Group: e.group})
	if err := dict.Check(term); err != nil {
		e.err = uitext.TermErrorText(err)
		a.bump()
		return
	}
	e.saving = true
	a.saveTerm(term, true)
}

// saveTerm writes a term (a new id for a new one); fromDialog closes the
// dialog when it worked, or shows why not.
func (a *app) saveTerm(term store.Term, fromDialog bool) {
	if term.ID == "" {
		term.ID = core.NewID(time.Now())
	}
	if term.CreatedAt.IsZero() {
		term.CreatedAt = time.Now()
	}
	term.UpdatedAt = time.Now()
	repo := a.lib.store.Dictionary()
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := repo.Put(ctx, term)
		a.post(func() {
			if fromDialog {
				a.dv.edit.saving = false
				if err != nil {
					a.dv.edit.err = uitext.TermErrorText(err)
					return
				}
				a.dv.editOpen = false
			} else if err != nil {
				a.toast(uitext.TermErrorText(err))
			}
			a.loadDict()
		})
	})
}

// deleteTerm deletes a term.
func (a *app) deleteTerm(term store.Term) {
	repo := a.lib.store.Dictionary()
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := repo.Delete(ctx, term.ID)
		a.post(func() {
			if err != nil && !errors.Is(err, core.ErrNotFound) {
				a.toast(i18n.T("Could not delete the term: %v", err))
				return
			}
			a.toast(i18n.T("Deleted “%s”", term.Term))
			a.loadDict()
		})
	})
}

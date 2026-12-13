package main

// The Dictionary page's categories (dictionary_page.go): a header per
// category that opens and closes it, New category…, Rename… and
// Delete… (its terms move to the default one). The default category is
// not stored and can be neither renamed nor deleted.

import (
	"context"
	"errors"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/icons"
	"github.com/hehehai/VoxtMini/internal/store"
)

// catEdit is the category dialog's fields: a new category when id is "".
type catEdit struct {
	id, name string
	err      string
	saving   bool
	created  time.Time
}

// catHeader is a category's row: open or close it, its count, and for
// one of the user's, Rename and Delete.
func (a *app) catHeader(it dictItem) {
	c := ui.Current()
	t := curTheme(c)
	k := tok(t)
	d := &a.dv
	cat := *it.cat
	if cat.ID == "" {
		cat.Name = i18n.T("Default")
	}
	open := !d.collapsed[cat.ID] || d.listFor != ""
	row := ui.Row().Key("cat-"+cat.ID).Style(
		s.Padding(px(t, 6), px(t, sp2)),
		s.Margin(px(t, sp2), px(t, sp4), 0),
		s.Radius(px(t, radiusControl)),
		s.Gap(px(t, sp2)),
		s.Align(s.Center),
		s.Hover(s.Background(k.Hover)),
	).Label(i18n.T("Category %s", cat.Name))
	row.OnClick(func() {
		if d.listFor == "" {
			if d.collapsed == nil {
				d.collapsed = map[string]bool{}
			}
			d.collapsed[cat.ID] = open
			d.items = nil
			a.bump()
		}
	})
	row.Children(func() {
		rot := float32(90)
		if !open {
			rot = 0
		}
		ui.Icon(icons.AltArrowRight.Linear).Style(s.Width(px(t, 14)), s.Height(px(t, 14)), s.TextColor(k.Text2), s.Rotate(rot))
		ui.Text(cat.Name).Style(s.FontWeight(600), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
		caption(i18n.N(it.count, "%d term", "%d terms", it.count)).Style(s.SingleLine(true))
		ui.Spacer()
		if cat.ID == "" {
			return
		}
		moreMenu(i18n.T("Actions of %s", cat.Name), func(m *ui.Menu) {
			m.Item(i18n.T("Rename")).OnClick(func() {
				a.openCategory(cat)
			})
			m.Item(i18n.T("Delete")).OnClick(func() {
				d.catDel, d.delCat = true, cat
				a.bump()
			})
		}).Key("cat-more-" + cat.ID)
	})
}

// openCategory opens the category dialog on cat (a new one without an
// id).
func (a *app) openCategory(cat store.Category) {
	d := &a.dv
	d.catOpen = true
	d.cat = catEdit{id: cat.ID, name: cat.Name, created: cat.CreatedAt}
	a.bump()
}

// categoryDialogs are the category dialog and Delete's confirmation.
func (a *app) categoryDialogs() {
	d := &a.dv
	if d.catOpen {
		e := &d.cat
		title := i18n.T("New category")
		if e.id != "" {
			title = i18n.T("Rename category")
		}
		openSig := bindSig(a, &d.catOpen)
		nameSig := bindSig(a, &e.name)
		dialogFrame("cat-dlg", openSig, title, "", 400, func() {
			ui.TextInput(nameSig).Placeholder(i18n.T("Work")).OnSubmit(func() {
				e.name = nameSig.Peek()
				a.saveCategory()
			}).OnChange(func() {
				e.name = nameSig.Peek()
				if e.err != "" {
					e.err = ""
					a.bump()
				}
			}).Key("cat-name").Label(i18n.T("Category name")).AutoFocus()
			if e.err != "" {
				warnLine(e.err)
			}
		}, func() {
			ui.Spacer()
			ui.Button(i18n.T("Cancel")).Key("cat-cancel").OnClick(func() {
				d.catOpen = false
				openSig.Set(false)
				a.bump()
			})
			primaryButton(i18n.T("Save")).Key("cat-save").Disabled(e.saving).OnClick(func() {
				e.name = nameSig.Peek()
				a.saveCategory()
			})
		})
	}
	if d.catDel {
		cat := d.delCat
		n := 0
		for _, t := range d.list {
			if t.Category == cat.ID {
				n++
			}
		}
		delSig := bindSig(a, &d.catDel)
		dialogFrame("cat-del", delSig, i18n.T("Delete “%s”?", cat.Name), "", 400, func() {
			if n > 0 || d.listFor != "" {
				ui.Text(i18n.T("Its terms move to Default."))
			} else {
				ui.Text(i18n.T("It has no terms."))
			}
		}, func() {
			ui.Spacer()
			ui.Button(i18n.T("Cancel")).Key("cat-del-cancel").AutoFocus().OnClick(func() {
				d.catDel = false
				delSig.Set(false)
				a.bump()
			})
			recordButton(i18n.T("Delete")).Key("cat-del-ok").OnClick(func() {
				d.catDel = false
				delSig.Set(false)
				a.deleteCategory(cat)
			})
		})
	}
}

// saveCategory checks and saves the dialog's category.
func (a *app) saveCategory() {
	e := &a.dv.cat
	name := strings.Join(strings.Fields(e.name), " ")
	switch {
	case name == "":
		e.err = i18n.T("Type a name.")
		a.bump()
		return
	case strings.EqualFold(name, i18n.T("Default")):
		e.err = i18n.T("A category with this name exists already.")
		a.bump()
		return
	}
	cat := store.Category{ID: e.id, Name: name, CreatedAt: e.created}
	if cat.ID == "" {
		cat.ID, cat.CreatedAt = core.NewID(time.Now()), time.Now()
	}
	e.saving = true
	repo := a.lib.store.Dictionary()
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := repo.PutCategory(ctx, cat)
		a.post(func() {
			e := &a.dv.cat
			e.saving = false
			switch {
			case errors.Is(err, core.ErrExists):
				e.err = i18n.T("A category with this name exists already.")
				return
			case err != nil:
				e.err = i18n.T("Could not save the category: %v", err)
				return
			}
			a.dv.catOpen = false
			a.loadDict()
		})
	})
}

// deleteCategory deletes a category; its terms move to the default one.
func (a *app) deleteCategory(cat store.Category) {
	repo := a.lib.store.Dictionary()
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := repo.DeleteCategory(ctx, cat.ID)
		a.post(func() {
			if err != nil && !errors.Is(err, core.ErrNotFound) {
				a.toast(i18n.T("Could not delete the category: %v", err))
				return
			}
			delete(a.dv.collapsed, cat.ID)
			a.dv.items = nil
			a.toast(i18n.T("Deleted “%s”", cat.Name))
			a.loadDict()
		})
	})
}

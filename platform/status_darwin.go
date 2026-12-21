package platform

import (
	"github.com/0xdsqr/gesso/gfx"
	"github.com/0xdsqr/gesso/internal/objc"
)

const nsVariableStatusItemLength = -1.0

// StatusItem is an item at the right of the menu bar, with an icon or text
// and a menu. Its methods must be called on the main goroutine, and do
// nothing once it is removed.
type StatusItem struct {
	opts   StatusItemOptions
	ns     objc.ID
	target objc.ID // receives the clicks
	runs   []func()
}

var statusItems = map[objc.ID]*StatusItem{} // by target

// NewStatusItem adds an item to the menu bar, which stays until it is removed
// or the app quits. Call it from [Options.Ready] or later. An item with
// neither an icon nor a title takes up space but shows nothing.
func NewStatusItem(o StatusItemOptions) *StatusItem {
	cls := class("GessoStatusTarget")
	if cls == 0 {
		var err error
		if cls, err = objc.NewClass("GessoStatusTarget", class("NSObject"), []string{"NSMenuDelegate"}, []objc.Method{
			onStatus("menuNeedsUpdate:", (*StatusItem).fill),
			onStatus("gessoItem:", func(s *StatusItem, item objc.ID) {
				if i := item.Int(sel("tag")); i >= 0 && i < len(s.runs) && s.runs[i] != nil {
					s.runs[i]()
				}
			}),
			onStatus("gessoClick:", func(s *StatusItem, _ objc.ID) {
				if s.opts.Click != nil {
					s.opts.Click()
				}
			}),
		}); err != nil {
			panic(err) // the name is gesso's own
		}
	}
	bar := class("NSStatusBar").Send(sel("systemStatusBar"))
	s := &StatusItem{
		opts:   o,
		ns:     bar.Send(sel("statusItemWithLength:"), nsVariableStatusItemLength).Send(sel("retain")),
		target: cls.Send(sel("alloc")).Send(sel("init")),
	}
	statusItems[s.target] = s
	if o.Menu != nil {
		m := newMenu("")
		m.Send(sel("setAutoenablesItems:"), false)
		m.Send(sel("setDelegate:"), s.target)
		s.ns.Send(sel("setMenu:"), m)
	} else {
		b := s.button()
		b.Send(sel("setTarget:"), s.target)
		b.Send(sel("setAction:"), sel("gessoClick:"))
	}
	s.SetTitle(o.Title)
	s.SetIcon(o.Icon)
	s.SetTooltip(o.Tooltip)
	return s
}

// onStatus returns a method of the target, taking an object, that runs fn
// with the item it belongs to.
func onStatus(name string, fn func(s *StatusItem, arg objc.ID)) objc.Method {
	return objc.Method{Name: name, Sig: objc.VoidID, Fn: func(self objc.ID, m *objc.Msg) {
		if s := statusItems[self]; s != nil {
			fn(s, m.ID())
		}
	}}
}

func (s *StatusItem) button() objc.ID { return s.ns.Send(sel("button")) }

// fill puts the current items in the menu, which is about to open.
func (s *StatusItem) fill(menu objc.ID) {
	s.runs = s.runs[:0]
	menu.Send(sel("removeAllItems"))
	s.add(menu, s.opts.Menu())
}

func (s *StatusItem) add(menu objc.ID, items []MenuItem) {
	for _, it := range items {
		if it.Separator {
			menu.Send(sel("addItem:"), menuSeparator())
			continue
		}
		ns := newCommandItem(it.Title, "gessoItem:", it.Key, it.Mods, s.target, len(s.runs))
		s.runs = append(s.runs, it.Run)
		ns.Send(sel("setEnabled:"), !it.Disabled)
		if it.Checked {
			ns.Send(sel("setState:"), 1)
		}
		if len(it.Items) > 0 {
			sub := newMenu(it.Title)
			sub.Send(sel("setAutoenablesItems:"), false)
			s.add(sub, it.Items)
			ns.Send(sel("setSubmenu:"), sub)
		}
		menu.Send(sel("addItem:"), ns)
	}
}

// SetTitle changes the text.
func (s *StatusItem) SetTitle(title string) {
	if s.ns != 0 {
		s.button().Send(sel("setTitle:"), nsString(title))
	}
}

// SetIcon changes the icon, or removes it if c is nil.
func (s *StatusItem) SetIcon(c *gfx.Canvas) {
	if s.ns == 0 {
		return
	}
	const imageLeft = 2
	var img objc.ID
	if c != nil && len(c.Pix) > 0 {
		img = nsImage(c, float64(c.Width)/float64(c.Scale), float64(c.Height)/float64(c.Scale))
		img.Send(sel("setTemplate:"), !s.opts.ColourIcon)
	}
	b := s.button()
	b.Send(sel("setImage:"), img)
	b.Send(sel("setImagePosition:"), imageLeft)
}

// SetTooltip changes the tooltip.
func (s *StatusItem) SetTooltip(text string) {
	if s.ns == 0 {
		return
	}
	var ns objc.ID
	if text != "" {
		ns = nsString(text)
	}
	b := s.button()
	b.Send(sel("setToolTip:"), ns)
	b.Send(sel("setAccessibilityLabel:"), ns)
}

// Remove takes the item out of the menu bar.
func (s *StatusItem) Remove() {
	if s.ns == 0 {
		return
	}
	class("NSStatusBar").Send(sel("systemStatusBar")).Send(sel("removeStatusItem:"), s.ns)
	delete(statusItems, s.target)
	// An item of the menu may be running this, so the objects have to last
	// until it returns. The button does not hold on to its target.
	if b := s.button(); s.opts.Menu == nil {
		b.Send(sel("setTarget:"), objc.ID(0))
	}
	s.ns.Send(sel("autorelease"))
	s.target.Send(sel("autorelease"))
	s.ns, s.target = 0, 0
}

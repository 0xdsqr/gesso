package platform

import (
	"crypto/rand"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/0xdsqr/gesso/internal/objc"
)

const (
	unAuthorizationSound = 1 << 1
	unAuthorizationAlert = 1 << 2

	unPresentSound  = 1 << 1
	unPresentList   = 1 << 3
	unPresentBanner = 1 << 4

	unDefaultAction = "com.apple.UNNotificationDefaultActionIdentifier"
	buttonAction    = "gesso.button."
)

var notes struct {
	center     objc.ID
	categories map[string]objc.ID // sets of buttons, by name, or nil until asked for
}

// notificationCenter returns the system's notification centre with gesso as
// its delegate.
func notificationCenter() (objc.ID, error) {
	if notes.center != 0 {
		return notes.center, nil
	}
	// Asking for the centre without a bundle throws.
	if !Bundled() {
		return 0, ErrNotBundled
	}
	if _, err := objc.Load("/System/Library/Frameworks/UserNotifications.framework/UserNotifications"); err != nil {
		return 0, fmt.Errorf("platform: %w", err)
	}
	notes.center = class("UNUserNotificationCenter").Send(sel("currentNotificationCenter"))
	notes.center.Send(sel("setDelegate:"), app.delegate)
	return notes.center, nil
}

// Notify shows a notification, even while the app is in front, and calls
// done, if not nil, with nil once the system has accepted it or with what
// went wrong. The first call makes the system ask the user whether the app may
// send notifications, and done waits for the answer. Call it from
// [Options.Ready] or later, on the main goroutine, where done runs too.
//
// Only a signed application bundle can send notifications; see
// [ErrNotBundled]. The command github.com/0xdsqr/gesso/cmd/bundle makes one,
// and the ad hoc signature it gives is enough, but macOS
// turns away apps in temporary folders with [ErrNotificationsOff].
func Notify(n Notification, done func(error)) {
	finish := func(err error) {
		if done != nil {
			done(err)
		}
	}
	center, err := notificationCenter()
	if err != nil {
		Post(func() { finish(err) })
		return
	}
	// The system calls back on threads of its own, so the callbacks only
	// carry their arguments to the main one.
	var allowed *objc.Block
	allowed = objc.NewBlock(func(m *objc.Msg) {
		ok, e := m.Bool(), retain(m.ID())
		Post(func() {
			freeLater(allowed)
			err := nsError(e)
			switch {
			case !ok && err != nil:
				finish(fmt.Errorf("%w: %w", ErrNotificationsOff, err))
			case !ok:
				finish(ErrNotificationsOff)
			default:
				withCategories(center, func() { sendNotification(center, n, finish) })
			}
		})
	})
	center.Send(sel("requestAuthorizationWithOptions:completionHandler:"),
		uint(unAuthorizationAlert|unAuthorizationSound), allowed)
}

// freeLater frees a block the system called on one of its own threads, which
// still lets go of the block after the call returns.
func freeLater(b *objc.Block) { time.AfterFunc(time.Minute, b.Free) }

// withCategories calls fn once it knows the sets of buttons that notifications
// from earlier runs may still be using.
func withCategories(center objc.ID, fn func()) {
	if notes.categories != nil {
		fn()
		return
	}
	var got *objc.Block
	got = objc.NewBlock(func(m *objc.Msg) {
		set := retain(m.ID())
		Post(func() {
			freeLater(got)
			if notes.categories == nil {
				notes.categories = map[string]objc.ID{}
				all := set.Send(sel("allObjects"))
				for i := range all.Uint(sel("count")) {
					c := all.Send(sel("objectAtIndex:"), i)
					notes.categories[goString(c.Send(sel("identifier")))] = c.Send(sel("retain"))
				}
			}
			set.Send(sel("release"))
			fn()
		})
	})
	center.Send(sel("getNotificationCategoriesWithCompletionHandler:"), got)
}

func sendNotification(center objc.ID, n Notification, finish func(error)) {
	c := class("UNMutableNotificationContent").Send(sel("alloc")).Send(sel("init")).Send(sel("autorelease"))
	c.Send(sel("setTitle:"), nsString(n.Title))
	c.Send(sel("setSubtitle:"), nsString(n.Subtitle))
	c.Send(sel("setBody:"), nsString(n.Body))
	if n.Sound {
		c.Send(sel("setSound:"), class("UNNotificationSound").Send(sel("defaultSound")))
	}
	if len(n.Buttons) > 0 {
		c.Send(sel("setCategoryIdentifier:"), nsString(notificationCategory(center, n.Buttons)))
	}
	if n.ID == "" {
		n.ID = rand.Text()
	}
	req := class("UNNotificationRequest").Send(sel("requestWithIdentifier:content:trigger:"), nsString(n.ID), c, objc.ID(0))
	var added *objc.Block
	added = objc.NewBlock(func(m *objc.Msg) {
		e := retain(m.ID())
		Post(func() {
			freeLater(added)
			finish(nsError(e))
		})
	})
	center.Send(sel("addNotificationRequest:withCompletionHandler:"), req, added)
}

// notificationCategory returns the name of the set of buttons, telling the
// system about it the first time. The system replaces the sets it knows with
// those it is given, so it gets all of them.
func notificationCategory(center objc.ID, buttons []string) string {
	name := fmt.Sprintf("gesso.%q", buttons)
	if notes.categories[name] != 0 {
		return name
	}
	actions := class("NSMutableArray").Send(sel("array"))
	for i, b := range buttons {
		actions.Send(sel("addObject:"), class("UNNotificationAction").Send(sel("actionWithIdentifier:title:options:"),
			nsString(buttonAction+strconv.Itoa(i)), nsString(b), uint(0)))
	}
	notes.categories[name] = class("UNNotificationCategory").Send(
		sel("categoryWithIdentifier:actions:intentIdentifiers:options:"),
		nsString(name), actions, class("NSArray").Send(sel("array")), uint(0)).Send(sel("retain"))
	all := class("NSMutableSet").Send(sel("set"))
	for _, c := range notes.categories {
		all.Send(sel("addObject:"), c)
	}
	center.Send(sel("setNotificationCategories:"), all)
	return name
}

// RemoveNotifications takes the notifications with the given IDs off the
// screen and out of Notification Center.
func RemoveNotifications(ids ...string) {
	center, err := notificationCenter()
	if err != nil || len(ids) == 0 {
		return
	}
	list := class("NSMutableArray").Send(sel("array"))
	for _, id := range ids {
		list.Send(sel("addObject:"), nsString(id))
	}
	center.Send(sel("removeDeliveredNotificationsWithIdentifiers:"), list)
}

// showNotification is asked how to show a notification that arrives while the
// app is in front, when the system would otherwise not show it.
func showNotification(_ objc.ID, m *objc.Msg) {
	m.ID() // the centre
	m.ID() // the notification
	m.ID().Invoke(uint(unPresentBanner | unPresentList | unPresentSound))
}

// notificationClicked is told that the user clicked a notification or one of
// its buttons.
func notificationClicked(_ objc.ID, m *objc.Msg) {
	m.ID() // the centre
	response, handled := retain(m.ID()), m.ID().Send(objc.Sel("copy"))
	Post(func() {
		action := goString(response.Send(sel("actionIdentifier")))
		id := goString(response.Send(sel("notification")).Send(sel("request")).Send(sel("identifier")))
		response.Send(sel("release"))
		if b, ok := notificationButton(action); ok && app.opts.NotificationClicked != nil {
			app.opts.NotificationClicked(id, b)
		}
		handled.Invoke()
		handled.Send(sel("release"))
	})
}

// notificationButton returns the index of the button an action names, or -1
// for the notification itself.
func notificationButton(action string) (int, bool) {
	if action == unDefaultAction {
		return -1, true
	}
	s, ok := strings.CutPrefix(action, buttonAction)
	i, err := strconv.Atoi(s)
	return i, ok && err == nil && i >= 0
}

// retain keeps an object an argument holds past the call it came with. Unlike
// most of this package it may be called on any thread.
func retain(id objc.ID) objc.ID { return id.Send(objc.Sel("retain")) }

// nsError returns the NSError e, which it releases, as an error, or nil if
// there is none.
func nsError(e objc.ID) error {
	if e == 0 {
		return nil
	}
	defer e.Send(sel("release"))
	return fmt.Errorf("%s (%s %d)", goString(e.Send(sel("localizedDescription"))),
		goString(e.Send(sel("domain"))), e.Int(sel("code")))
}

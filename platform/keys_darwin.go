package platform

import (
	"github.com/0xdsqr/gesso/input"
	"github.com/0xdsqr/gesso/internal/objc"
)

// keyCodes gives the place on the keyboard for each of the numbers macOS has
// for keys.
var keyCodes = [128]input.Code{
	0: input.CodeA, 1: input.CodeS, 2: input.CodeD, 3: input.CodeF, 4: input.CodeH, 5: input.CodeG, 6: input.CodeZ,
	7: input.CodeX, 8: input.CodeC, 9: input.CodeV, 10: input.CodeNonUSBackslash, 11: input.CodeB, 12: input.CodeQ,
	13: input.CodeW, 14: input.CodeE, 15: input.CodeR, 16: input.CodeY, 17: input.CodeT, 18: input.Code1,
	19: input.Code2, 20: input.Code3, 21: input.Code4, 22: input.Code6, 23: input.Code5, 24: input.CodeEqual,
	25: input.Code9, 26: input.Code7, 27: input.CodeMinus, 28: input.Code8, 29: input.Code0,
	30: input.CodeRightBracket, 31: input.CodeO, 32: input.CodeU, 33: input.CodeLeftBracket, 34: input.CodeI,
	35: input.CodeP, 36: input.CodeEnter, 37: input.CodeL, 38: input.CodeJ, 39: input.CodeQuote, 40: input.CodeK,
	41: input.CodeSemicolon, 42: input.CodeBackslash, 43: input.CodeComma, 44: input.CodeSlash, 45: input.CodeN,
	46: input.CodeM, 47: input.CodePeriod, 48: input.CodeTab, 49: input.CodeSpace, 50: input.CodeBackquote,
	51: input.CodeBackspace, 53: input.CodeEscape, 54: input.CodeRightCommand, 55: input.CodeLeftCommand,
	56: input.CodeLeftShift, 57: input.CodeCapsLock, 58: input.CodeLeftOption, 59: input.CodeLeftControl,
	60: input.CodeRightShift, 61: input.CodeRightOption, 62: input.CodeRightControl, 63: input.CodeFn,
	64: input.CodeF17, 65: input.CodeKeypadPeriod, 67: input.CodeKeypadMultiply, 69: input.CodeKeypadPlus,
	71: input.CodeNumLock, 75: input.CodeKeypadDivide, 76: input.CodeKeypadEnter, 78: input.CodeKeypadMinus,
	79: input.CodeF18, 80: input.CodeF19, 81: input.CodeKeypadEqual, 82: input.CodeKeypad0, 83: input.CodeKeypad1,
	84: input.CodeKeypad2, 85: input.CodeKeypad3, 86: input.CodeKeypad4, 87: input.CodeKeypad5,
	88: input.CodeKeypad6, 89: input.CodeKeypad7, 90: input.CodeF20, 91: input.CodeKeypad8, 92: input.CodeKeypad9,
	93: input.CodeYen, 94: input.CodeRo, 95: input.CodeKeypadComma, 96: input.CodeF5, 97: input.CodeF6,
	98: input.CodeF7, 99: input.CodeF3, 100: input.CodeF8, 101: input.CodeF9, 102: input.CodeEisu,
	103: input.CodeF11, 104: input.CodeKana, 105: input.CodeF13, 106: input.CodeF16, 107: input.CodeF14,
	109: input.CodeF10, 111: input.CodeF12, 113: input.CodeF15, 114: input.CodeInsert, 115: input.CodeHome,
	116: input.CodePageUp, 117: input.CodeDelete, 118: input.CodeF4, 119: input.CodeEnd, 120: input.CodeF2,
	121: input.CodePageDown, 122: input.CodeF1, 123: input.CodeArrowLeft, 124: input.CodeArrowRight,
	125: input.CodeArrowDown, 126: input.CodeArrowUp,
}

func keyCode(ev objc.ID) input.Code {
	if k := ev.Uint(sel("keyCode")) & 0xFFFF; k < uint(len(keyCodes)) {
		return keyCodes[k]
	}
	return 0
}

// modifierBits are the parts of an event's flags that say whether one key is
// down, where the ones for [input.Modifiers] do not tell left from right.
var modifierBits = map[input.Code]uint{
	input.CodeLeftControl:  1 << 0,
	input.CodeLeftShift:    1 << 1,
	input.CodeRightShift:   1 << 2,
	input.CodeLeftCommand:  1 << 3,
	input.CodeRightCommand: 1 << 4,
	input.CodeLeftOption:   1 << 5,
	input.CodeRightOption:  1 << 6,
	input.CodeRightControl: 1 << 13,
	input.CodeCapsLock:     1 << 16,
	input.CodeFn:           1 << 23,
}

func modifierEvent(ev objc.ID) input.Event {
	code := keyCode(ev)
	bit, ok := modifierBits[code]
	if !ok {
		return input.Event{}
	}
	return input.Event{Kind: input.ModifierKey, Code: code, Mods: modifiers(ev), Down: ev.Uint(sel("modifierFlags"))&bit != 0}
}

const nsEventTypeKeyUp = 11

// applicationMethods are those of gesso's NSApplication.
func applicationMethods() []objc.Method {
	return []objc.Method{
		{Name: "sendEvent:", Sig: objc.VoidID, Fn: func(self objc.ID, m *objc.Msg) {
			ev := m.ID()
			if ev.Uint(sel("type")) == nsEventTypeKeyUp && ev.Uint(sel("modifierFlags"))&nsModCommand != 0 {
				// NSApplication keeps a key let go while Command is held to
				// itself, and the window would think it still down.
				if w := app.byWindow[self.Send(sel("keyWindow"))]; w != nil {
					w.ns.Send(sel("sendEvent:"), ev)
					return
				}
			}
			self.SendSuper(class("NSApplication"), sel("sendEvent:"), ev)
		}},
	}
}

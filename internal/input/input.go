// Package input turns what a terminal sends into key presses, and edits a
// text field with them. It is for a screen that takes every key itself; the
// questions of a plain run read their answers with term.Answer.
package input

import (
	"bytes"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Key is what a press does.
type Key int

const (
	Other Key = iota // a key nothing has a use for
	Text             // typed or pasted text
	Enter
	Newline // Alt-Enter or Ctrl-J: a line break in the text
	Esc
	Interrupt // Ctrl-C
	Tab
	BackTab
	Up
	Down
	Left
	Right
	WordLeft
	WordRight
	Home
	End
	Backspace
	Delete
	DeleteWord
	DeleteLine
	DeleteRest
)

// Press is one key press, with the text when it types some.
type Press struct {
	Key  Key
	Text string
}

// Decoder turns a terminal's bytes into presses.
//
// Esc alone and the start of an arrow key are the same byte. A terminal sends
// an arrow key whole, so an Esc that ends what one read returned was pressed
// alone. That tells them apart without waiting for a byte that may not come.
type Decoder struct {
	rest    []byte // a key or character cut short by the end of a read
	pasting bool
	pasted  []byte
}

const (
	pasteStart = "200~"
	pasteEnd   = "\x1b[201~"
)

var controls = map[byte]Key{
	'\r': Enter, '\n': Newline, '\t': Tab, 0x03: Interrupt,
	0x7f: Backspace, 0x08: Backspace, 0x17: DeleteWord, 0x15: DeleteLine, 0x0b: DeleteRest,
	0x01: Home, 0x05: End, 0x02: Left, 0x06: Right, 0x10: Up, 0x0e: Down,
}

// Feed takes what one read returned and gives the presses in it.
func (d *Decoder) Feed(chunk []byte) []Press {
	b := append(d.rest, chunk...)
	d.rest = nil
	var out []Press
	typed := func(s string) {
		if n := len(out); n > 0 && out[n-1].Key == Text {
			out[n-1].Text += s
			return
		}
		out = append(out, Press{Text, s})
	}
	for len(b) > 0 {
		if d.pasting {
			text, after, ended := bytes.Cut(b, []byte(pasteEnd))
			if !ended {
				// The marker itself may be cut short.
				keep := 0
				for n := min(len(b), len(pasteEnd)-1); n > 0; n-- {
					if strings.HasPrefix(pasteEnd, string(b[len(b)-n:])) {
						keep = n
						break
					}
				}
				d.pasted = append(d.pasted, b[:len(b)-keep]...)
				d.rest = bytes.Clone(b[len(b)-keep:])
				return out
			}
			if s := cleanPaste(string(append(d.pasted, text...))); s != "" {
				typed(s)
			}
			d.pasting, d.pasted, b = false, nil, after
			continue
		}
		switch c := b[0]; {
		case c == 0x1b:
			n, key, whole := escape(b)
			if !whole {
				d.rest = bytes.Clone(b)
				return out
			}
			if key == Text { // only a paste's start says this
				d.pasting = true
			} else {
				out = append(out, Press{Key: key})
			}
			b = b[n:]
		case c < 0x20 || c == 0x7f:
			out = append(out, Press{Key: controls[c]})
			b = b[1:]
		case !utf8.FullRune(b):
			d.rest = bytes.Clone(b)
			return out
		default:
			r, n := utf8.DecodeRune(b)
			if r != utf8.RuneError {
				typed(string(r))
			}
			b = b[n:]
		}
	}
	return out
}

// escape reads the key at the start of b, which begins with Esc: how many
// bytes it takes, and which it is, Text standing for the start of a paste.
// whole is false when the read ended inside it.
func escape(b []byte) (n int, key Key, whole bool) {
	if len(b) == 1 || b[1] == 0x1b {
		return 1, Esc, true
	}
	switch b[1] {
	case 'O':
		if len(b) < 3 {
			return 0, Other, false
		}
		return 3, final(b[2], ""), true
	case '[':
		for i := 2; i < len(b); i++ {
			if b[i] >= 0x40 && b[i] <= 0x7e {
				return i + 1, final(b[i], string(b[2:i])), true
			}
		}
		return 0, Other, false
	case '\r', '\n':
		return 2, Newline, true
	case 0x7f, 0x08:
		return 2, DeleteWord, true
	case 'b':
		return 2, WordLeft, true
	case 'f':
		return 2, WordRight, true
	}
	_, size := utf8.DecodeRune(b[1:])
	return 1 + size, Other, true
}

// final is the key an escape sequence ends as, params being what came before
// its last byte: "1;3" with Option or Alt held, "1;5" with Ctrl.
func final(c byte, params string) Key {
	number, modifier, _ := strings.Cut(params, ";")
	word := modifier == "3" || modifier == "5" || modifier == "9"
	switch c {
	case 'A':
		return Up
	case 'B':
		return Down
	case 'C':
		if word {
			return WordRight
		}
		return Right
	case 'D':
		if word {
			return WordLeft
		}
		return Left
	case 'H':
		return Home
	case 'F':
		return End
	case 'Z':
		return BackTab
	case '~':
		switch number {
		case "1", "7":
			return Home
		case "4", "8":
			return End
		case "3":
			return Delete
		case strings.TrimSuffix(pasteStart, "~"):
			return Text
		}
	}
	return Other
}

// cleanPaste keeps a paste's text and line breaks, and leaves out the
// terminal codes that came along with it.
func cleanPaste(s string) string {
	s = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\t", "  ").Replace(s)
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			if n, _, whole := escape([]byte(s[i:])); whole {
				i += n
			} else {
				i++
			}
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == '\n' || r != utf8.RuneError && !unicode.IsControl(r) {
			b.WriteRune(r)
		}
		i += n
	}
	return b.String()
}

// Field is a text being typed, with the cursor in it.
type Field struct {
	Text []rune
	At   int // the cursor, as an index into Text
}

func (f *Field) String() string { return string(f.Text) }

// Edit applies a press to the field, and reports whether it was one that
// edits or moves in a text.
func (f *Field) Edit(p Press) bool {
	switch p.Key {
	case Text:
		f.insert(p.Text)
	case Newline:
		f.insert("\n")
	case Left:
		f.At = max(f.At-1, 0)
	case Right:
		f.At = min(f.At+1, len(f.Text))
	case WordLeft:
		f.At = f.wordLeft()
	case WordRight:
		f.At = f.wordRight()
	case Home:
		f.At = 0
	case End:
		f.At = len(f.Text)
	case Backspace:
		f.cut(max(f.At-1, 0), f.At)
	case Delete:
		f.cut(f.At, min(f.At+1, len(f.Text)))
	case DeleteWord:
		f.cut(f.wordLeft(), f.At)
	case DeleteLine:
		f.cut(0, len(f.Text))
	case DeleteRest:
		f.cut(f.At, len(f.Text))
	default:
		return false
	}
	return true
}

func (f *Field) insert(s string) {
	r := []rune(s)
	text := make([]rune, 0, len(f.Text)+len(r))
	text = append(append(append(text, f.Text[:f.At]...), r...), f.Text[f.At:]...)
	f.Text, f.At = text, f.At+len(r)
}

func (f *Field) cut(from, to int) {
	f.Text = append(f.Text[:from:from], f.Text[to:]...)
	f.At = from
}

func (f *Field) wordLeft() int {
	at := f.At
	for at > 0 && unicode.IsSpace(f.Text[at-1]) {
		at--
	}
	for at > 0 && !unicode.IsSpace(f.Text[at-1]) {
		at--
	}
	return at
}

func (f *Field) wordRight() int {
	at := f.At
	for at < len(f.Text) && unicode.IsSpace(f.Text[at]) {
		at++
	}
	for at < len(f.Text) && !unicode.IsSpace(f.Text[at]) {
		at++
	}
	return at
}

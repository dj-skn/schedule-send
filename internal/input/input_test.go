package input

import (
	"reflect"
	"testing"
)

func TestDecoder(t *testing.T) {
	text := func(s string) Press { return Press{Text, s} }
	key := func(k Key) Press { return Press{Key: k} }
	for _, tc := range []struct {
		name   string
		chunks []string
		want   []Press
	}{
		{"text runs together", []string{"héllo ✓"}, []Press{text("héllo ✓")}},
		{"a lone Esc", []string{"\x1b"}, []Press{key(Esc)}},
		{"text, then Esc", []string{"ab\x1b"}, []Press{text("ab"), key(Esc)}},
		{"Esc twice", []string{"\x1b\x1b"}, []Press{key(Esc), key(Esc)}},
		{"arrows, both forms", []string{"\x1b[A\x1b[B\x1bOC\x1bOD"}, []Press{key(Up), key(Down), key(Right), key(Left)}},
		{"an arrow in two reads", []string{"\x1b[", "A"}, []Press{key(Up)}},
		{"by word, as macOS and Linux send it", []string{"\x1bb\x1bf\x1b[1;3D\x1b[1;5C"}, []Press{key(WordLeft), key(WordRight), key(WordLeft), key(WordRight)}},
		{"Tab and Shift-Tab", []string{"\t\x1b[Z"}, []Press{key(Tab), key(BackTab)}},
		{"Enter, Alt-Enter and Ctrl-J", []string{"\r", "\x1b\r", "\n"}, []Press{key(Enter), key(Newline), key(Newline)}},
		{"Home, End and Delete", []string{"\x1b[H\x1b[4~\x1b[3~"}, []Press{key(Home), key(End), key(Delete)}},
		{"unused keys", []string{"\x1b[15~\x1bx\x07"}, []Press{key(Other), key(Other), key(Other)}},
		{"a character in two reads", []string{"\xc3", "\xa9"}, []Press{text("é")}},
		{"a paste keeps its line breaks and is not Enter", []string{"\x1b[200~one\r\ntwo\rthree\x1b[201~\r"}, []Press{text("one\ntwo\nthree"), key(Enter)}},
		{"a paste in pieces, its end cut short", []string{"\x1b[200~on", "e\x1b[20", "1~x"}, []Press{text("onex")}},
		{"a paste loses colour codes", []string{"\x1b[200~\x1b[31mred\x1b[0m\x1b[201~"}, []Press{text("red")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var d Decoder
			var got []Press
			for _, c := range tc.chunks {
				for _, p := range d.Feed([]byte(c)) {
					if n := len(got); n > 0 && p.Key == Text && got[n-1].Key == Text {
						got[n-1].Text += p.Text
						continue
					}
					got = append(got, p)
				}
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFieldEdits(t *testing.T) {
	var f Field
	for _, step := range []struct {
		press Press
		text  string
		at    int
	}{
		{Press{Text, "check the build"}, "check the build", 15},
		{Press{Key: WordLeft}, "check the build", 10},
		{Press{Key: WordLeft}, "check the build", 6},
		{Press{Key: WordRight}, "check the build", 9},
		{Press{Text, " new"}, "check the new build", 13},
		{Press{Key: DeleteWord}, "check the  build", 10},
		{Press{Key: Backspace}, "check the build", 9},
		{Press{Key: Delete}, "check thebuild", 9},
		{Press{Key: Newline}, "check the\nbuild", 10},
		{Press{Key: DeleteRest}, "check the\n", 10},
		{Press{Key: Home}, "check the\n", 0},
		{Press{Key: Left}, "check the\n", 0},
		{Press{Key: Backspace}, "check the\n", 0},
		{Press{Key: DeleteLine}, "", 0},
		{Press{Key: Delete}, "", 0},
	} {
		if !f.Edit(step.press) {
			t.Fatalf("%v was not taken", step.press)
		}
		if f.String() != step.text || f.At != step.at {
			t.Fatalf("after %v: %q at %d, want %q at %d", step.press, f.String(), f.At, step.text, step.at)
		}
	}
	if f.Edit(Press{Key: Up}) || f.Edit(Press{Key: Enter}) {
		t.Error("a key that does not edit was taken")
	}
}

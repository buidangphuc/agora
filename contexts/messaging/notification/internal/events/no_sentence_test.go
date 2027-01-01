package events_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

func TestTheHandlersWriteNoSentence(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	read := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		read++
		for i, line := range strings.Split(string(source), "\n") {
			if strings.IndexFunc(line, vietnameseLetter) >= 0 {
				t.Errorf("%s:%d holds a Vietnamese letter: %s", file, i+1, strings.TrimSpace(line))
			}
		}
	}
	if read == 0 {
		t.Fatal("no source file read")
	}
}

func vietnameseLetter(r rune) bool {
	return r > unicode.MaxASCII && (unicode.IsLetter(r) || unicode.Is(unicode.Mn, r))
}

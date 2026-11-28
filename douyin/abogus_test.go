package douyin

import "testing"

func TestGenerateABogusWithAlphabets(t *testing.T) {
	alphabet0 := "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	alphabet1 := "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz+/"
	value, err := GenerateABogusWithAlphabets("aid=6383&foo=bar", "Mozilla/5.0", alphabet0, alphabet1)
	if err != nil {
		t.Fatal(err)
	}
	if value == "" {
		t.Fatal("expected a non-empty signature")
	}
}

func TestGenerateABogusUsesBundledAlphabets(t *testing.T) {
	value := GenerateABogus("aid=6383&foo=bar", "Mozilla/5.0")
	if value == "" {
		t.Fatal("expected bundled a_bogus alphabets to produce a signature")
	}
}

func TestGenerateABogusRejectsInvalidAlphabet(t *testing.T) {
	if _, err := GenerateABogusWithAlphabets("", "", "short", "also-short"); err == nil {
		t.Fatal("expected invalid alphabet error")
	}
	alphabet := "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789++"
	if _, err := GenerateABogusWithAlphabets("", "", alphabet, alphabet); err == nil {
		t.Fatal("expected duplicate alphabet byte error")
	}
}

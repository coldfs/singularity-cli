package converter

import "testing"

func TestWikiToMarkdownInline(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		// Regression: a hyphen between Cyrillic words must NOT be treated as
		// strikethrough. Previously "не-Пн / не-Вс" became "не~~Пн / не~~Вс".
		{"hyphen between cyrillic", "не-Пн / не-Вс границу", "не-Пн / не-Вс границу"},
		// Underscore inside a Cyrillic identifier must NOT become italic.
		{"underscore in cyrillic word", "моя_переменная_имя", "моя_переменная_имя"},

		// Real emphasis still works.
		{"real strikethrough", "это -удалено- тут", "это ~~удалено~~ тут"},
		{"real italic", "это _курсив_ тут", "это *курсив* тут"},
		{"real italic cyrillic", "слово _важное_ слово", "слово *важное* слово"},
		{"bold", "*жирный*", "**жирный**"},
		{"monospace", "{{code}}", "`code`"},
	}

	for _, c := range cases {
		if got := WikiToMarkdown(c.in); got != c.want {
			t.Errorf("%s: WikiToMarkdown(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

func TestWikiToMarkdownLists(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		// Ordered list items with a leading space must render consistently,
		// not mix "1." with a literal "#".
		{
			"ordered list with leading space",
			"# one\n # two\n # three",
			"1. one\n1. two\n1. three",
		},
		{
			"unordered list with leading space",
			"* a\n * b",
			"- a\n- b",
		},
		{
			"nested ordered via marker count",
			"# top\n## sub",
			"1. top\n   1. sub",
		},
	}

	for _, c := range cases {
		if got := WikiToMarkdown(c.in); got != c.want {
			t.Errorf("%s:\n got: %q\nwant: %q", c.name, got, c.want)
		}
	}
}

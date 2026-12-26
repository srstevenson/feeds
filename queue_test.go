package main

import (
	"io"
	"os"
	"strings"
	"testing"
)

func TestQueue(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_STATE_HOME", dir)
	stubBrowser(t, dir)
	runCLI(t, "add", serveFeed(t, `<feed xmlns:media="http://search.yahoo.com/mrss/">
		<title>News</title>
		<entry><link href="https://example.org/later"/></entry>
		<entry><link href="https://example.org/dismiss"/></entry>
		<entry><title>Watch this</title><link href="https://example.org/video"/>
			<media:group><media:content medium="video" duration="872"/></media:group></entry>
		<entry><link href="https://example.org/next"/></entry>
	</feed>`))
	var out, stderr strings.Builder
	if code := cli([]string{"--limit", "1"}, strings.NewReader("?\ns\nd\na\no\n"), &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	prompts := out.String()
	if !strings.Contains(prompts, "[3/4] News\nWatch this (14:32)\nhttps://example.org/video") ||
		!strings.Contains(prompts, "Queued: 1 | Videos: 1 | Known duration: 14:32") ||
		strings.Contains(prompts, "[4/4]") {
		t.Fatalf("unexpected prompts: %s", prompts)
	}
	if data, err := os.ReadFile(os.Getenv("LOG")); err != nil || string(data) != "https://example.org/video\n" {
		t.Fatalf("opened: %q, %v", data, err)
	}
	if got := runCLI(t, "history"); got != "https://example.org/dismiss\nhttps://example.org/video\n" {
		t.Fatalf("history: %q", got)
	}
	if got := runCLI(t, "preview"); got != "https://example.org/later\nhttps://example.org/next\n" {
		t.Fatalf("remaining: %q", got)
	}
}

func TestQueueDecisions(t *testing.T) {
	entries := []entry{{link: "one"}, {link: "two"}, {link: "three"}}
	for input, want := range map[string]string{
		"a\na\no\n":    "one two",
		"a\ns\na\no\n": "one three",
		"a\nq\n":       "",
		"a\n":          "",
		"s\ns\ns\n":    "",
	} {
		queue, err := buildQueue(entries, defaultLimit, strings.NewReader(input), io.Discard, nil)
		var links []string
		for _, e := range queue {
			links = append(links, e.link)
		}
		if err != nil || strings.Join(links, " ") != want {
			t.Errorf("%q: got %v, %v; want %q", input, links, err, want)
		}
	}
}

func TestDuration(t *testing.T) {
	for value, want := range map[string]int{"872": 872, "14:32": 872, "1:14:32": 4472, "1:60": 0, "bad": 0, "": 0} {
		if got := parseDuration(value); got != want {
			t.Errorf("%q: got %d, want %d", value, got, want)
		}
	}
}

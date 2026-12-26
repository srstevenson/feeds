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
		<entry><published>2026-02-10T23:30:00-08:00</published>
			<updated>2026-02-13T12:00:00Z</updated>
			<title>Watch this</title><link href="https://example.org/video"/>
			<media:group><media:content medium="video" duration="872"/></media:group></entry>
		<entry><updated>2026-02-12T12:00:00Z</updated><link href="https://example.org/next"/></entry>
	</feed>`))
	prompts := runWithInput(t, "?\ns\nd\na\no\n")
	if !strings.HasSuffix(prompts, "[o]pen queue  [q]uit > ") ||
		!strings.Contains(prompts, "[3/4] News (2026-02-10)\nWatch this (14:32)\nhttps://example.org/video") ||
		!strings.Contains(prompts, "[4/4] News (updated 2026-02-12)\nhttps://example.org/next\n[a]dd") {
		t.Fatalf("unexpected prompts: %s", prompts)
	}
	if data, err := os.ReadFile(os.Getenv("LOG")); err != nil || string(data) != "https://example.org/video\n" {
		t.Fatalf("opened: %q, %v", data, err)
	}
	if got := runCLI(t, "history"); got != "https://example.org/dismiss\nhttps://example.org/video\n" {
		t.Fatalf("history: %q", got)
	}
	remaining := runWithInput(t, "s\ns\n")
	if !strings.Contains(remaining, "[1/2] News\nhttps://example.org/later") ||
		!strings.Contains(remaining, "[2/2] News (updated 2026-02-12)\nhttps://example.org/next") {
		t.Fatalf("remaining: %s", remaining)
	}
}

func TestQueueHyperlink(t *testing.T) {
	var prompt strings.Builder
	e := entry{title: "News | Blog", link: "https://example.org", seconds: 65}
	e.writePrompt(&prompt, terminalStyle)
	if got, want := prompt.String(), "\n\x1b[1m\x1b]8;;https://example.org\x1b\\News | Blog\x1b]8;;\x1b\\\x1b[22m (1:05)\n"; got != want {
		t.Errorf("linked title: got %q, want %q", got, want)
	}
	prompt.Reset()
	entry{link: e.link}.writePrompt(&prompt, terminalStyle)
	if got := prompt.String(); got != "\n"+e.link+"\n" {
		t.Errorf("untitled entry: %q", got)
	}
}

func TestShortcut(t *testing.T) {
	if got := terminalStyle.shortcut("add"); got != "[\x1b[1ma\x1b[22m]dd" {
		t.Errorf("terminal shortcut: %q", got)
	}
	if got := (promptStyle{}).shortcut("add"); got != "[a]dd" {
		t.Errorf("plain shortcut: %q", got)
	}
}

func TestQueueSummary(t *testing.T) {
	for _, tt := range []struct {
		total, videos, seconds int
		want                   string
	}{
		{1, 0, 0, "Queued: 1 article"},
		{37, 37, 0, "Queued: 37 videos"},
		{2, 1, 872, "Queued: 1 article, 1 video (14:32 known)"},
		{37, 34, 8040, "Queued: 3 articles, 34 videos (2:14:00 known)"},
	} {
		if got := queueSummary(tt.total, tt.videos, tt.seconds); got != tt.want {
			t.Errorf("got %q, want %q", got, tt.want)
		}
	}
}

func TestFinalQueuePrompt(t *testing.T) {
	var out strings.Builder
	_, err := buildQueue([]entry{{link: "one"}}, strings.NewReader("a\nq\n"), &out, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(out.String(), "\nQueued: 1 article\n[o]pen queue  [q]uit > ") {
		t.Errorf("final prompt: %q", out.String())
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
		queue, err := buildQueue(entries, strings.NewReader(input), io.Discard, nil)
		var links []string
		for _, e := range queue {
			links = append(links, e.link)
		}
		if err != nil || strings.Join(links, " ") != want {
			t.Errorf("%q: got %v, %v; want %q", input, links, err, want)
		}
	}
}

func TestQueueBeyondTenLinks(t *testing.T) {
	entries := make([]entry, 12)
	input := strings.NewReader(strings.Repeat("a\n", len(entries)) + "o\n")
	queue, err := buildQueue(entries, input, io.Discard, nil)
	if err != nil || len(queue) != len(entries) {
		t.Fatalf("queued %d of %d links: %v", len(queue), len(entries), err)
	}
}

func TestDuration(t *testing.T) {
	for value, want := range map[string]int{"872": 872, "14:32": 872, "1:14:32": 4472, "1:60": 0, "bad": 0, "": 0} {
		if got := parseDuration(value); got != want {
			t.Errorf("%q: got %d, want %d", value, got, want)
		}
	}
}

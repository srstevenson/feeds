package main

import (
	"cmp"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

const defaultLimit = 10

func main() {
	limit := flag.Int("limit", defaultLimit, "")
	open := flag.Bool("open", true, "")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage: rssopen [--limit n] [--open=false] [feeds-file]")
		fmt.Fprintln(os.Stderr, "       rssopen edit [feeds-file]")
		fmt.Fprintln(os.Stderr, "Default feeds file: $XDG_CONFIG_HOME/rssopen/feeds or ~/.config/rssopen/feeds")
		fmt.Fprintf(os.Stderr, "  --limit n     maximum number of unseen links per run (default %d)\n", defaultLimit)
		fmt.Fprintln(os.Stderr, "  --open=false  print links without opening them or marking them seen")
	}
	flag.Parse()
	var err error
	switch {
	case flag.Arg(0) == "edit":
		edit := flag.NewFlagSet("rssopen edit", flag.ExitOnError)
		edit.Usage = func() { fmt.Fprintln(os.Stderr, "Usage: rssopen edit [feeds-file]") }
		_ = edit.Parse(flag.Args()[1:])
		if flag.NFlag() != 0 || edit.NArg() > 1 {
			edit.Usage()
			os.Exit(2)
		}
		err = editFeeds(edit.Arg(0))
	case flag.NArg() > 1:
		flag.Usage()
		os.Exit(2)
	case *limit < 1:
		fmt.Fprintln(os.Stderr, "rssopen: --limit must be at least 1")
		os.Exit(2)
	default:
		err = run(flag.Arg(0), *limit, *open, os.Stdout)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "rssopen:", err)
		os.Exit(1)
	}
}

func xdgHome(key, fallback string) (string, error) {
	if dir := os.Getenv(key); filepath.IsAbs(dir) {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, fallback), nil
}

func feedsPath(path string) (string, error) {
	if path != "" {
		return path, nil
	}
	config, err := xdgHome("XDG_CONFIG_HOME", ".config")
	if err != nil {
		return "", err
	}
	return filepath.Join(config, "rssopen", "feeds"), nil
}

func editFeeds(path string) error {
	path, err := feedsPath(path)
	if err != nil {
		return err
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}

	editor := strings.Fields(cmp.Or(
		strings.TrimSpace(os.Getenv("VISUAL")),
		strings.TrimSpace(os.Getenv("EDITOR")),
		"vi",
	))
	cmd := exec.Command(editor[0], append(editor[1:], path)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func run(path string, limit int, open bool, out io.Writer) (err error) {
	path, err = feedsPath(path)
	if err != nil {
		return err
	}
	feeds, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	state, err := xdgHome("XDG_STATE_HOME", ".local/state")
	if err != nil {
		return err
	}
	dir := filepath.Join(state, "rssopen")
	seenPath := filepath.Join(dir, "seen")
	data, err := os.ReadFile(seenPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var file *os.File
	if open {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		file, err = os.OpenFile(seenPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, file.Close()) }()
	}
	seen := make(map[string]bool)
	for line := range strings.SplitSeq(string(data), "\n") {
		seen[line] = true
	}

	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	var next time.Time
	for _, link := range oldestUnseen(string(feeds), seen, limit) {
		time.Sleep(time.Until(next))
		if _, err := fmt.Fprintln(out, link); err != nil {
			return err
		}
		if !open {
			continue
		}
		err := exec.Command(opener, link).Run()
		next = time.Now().Add(time.Second)
		if err != nil {
			fmt.Fprintf(os.Stderr, "rssopen: opening %s: %v\n", link, err)
			continue
		}
		if _, err := fmt.Fprintln(file, link); err != nil {
			return err
		}
	}
	return nil
}

func oldestUnseen(feeds string, seen map[string]bool, limit int) []string {
	var entries []entry
	for line := range strings.SplitSeq(feeds, "\n") {
		source := strings.TrimSpace(line)
		if source == "" || strings.HasPrefix(source, "#") {
			continue
		}
		items, err := fetch(source)
		if err != nil {
			fmt.Fprintf(os.Stderr, "rssopen: %s: %v\n", source, err)
			continue
		}
		for _, item := range items {
			if !seen[item.link] {
				entries = append(entries, item)
			}
		}
	}
	slices.SortStableFunc(entries, func(a, b entry) int { return a.date.Compare(b.date) })

	// A URL may appear in multiple feeds with different dates.
	var links []string
	for _, item := range entries {
		if slices.Contains(links, item.link) {
			continue
		}
		links = append(links, item.link)
		if len(links) == limit {
			break
		}
	}
	return links
}

var client = http.Client{Timeout: 20 * time.Second}

func get(source string) (*http.Response, error) {
	resp, err := client.Get(source)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("HTTP %s", resp.Status)
	}
	return resp, nil
}

var channelID = regexp.MustCompile(`^UC[\w-]{22}$`)
var linkTag = regexp.MustCompile(`(?i)<link\s+[^>]*>`)
var canonicalRel = regexp.MustCompile(`(?i)\srel\s*=\s*["']canonical["']`)
var channelHref = regexp.MustCompile(`(?i)\shref\s*=\s*["']https://www\.youtube\.com/channel/(UC[\w-]{22})/?["']`)

func canonicalChannel(page []byte) string {
	for _, tag := range linkTag.FindAll(page, -1) {
		if !canonicalRel.Match(tag) {
			continue
		}
		if match := channelHref.FindSubmatch(tag); match != nil {
			return string(match[1])
		}
	}
	return ""
}

func feedURL(source string) (string, error) {
	u, err := url.Parse(source)
	if err != nil {
		return "", err
	}
	switch strings.ToLower(u.Hostname()) {
	case "youtube.com", "www.youtube.com", "m.youtube.com":
	default:
		return source, nil
	}
	path := strings.Trim(u.Path, "/")
	id := path
	if rest, ok := strings.CutPrefix(path, "channel/"); ok {
		id, _, _ = strings.Cut(rest, "/")
	}
	if strings.HasPrefix(path, "@") {
		handle, _, _ := strings.Cut(path, "/")
		resp, err := get("https://www.youtube.com/" + url.PathEscape(handle))
		if err != nil {
			return "", err
		}
		defer func() { _ = resp.Body.Close() }()
		page, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			return "", err
		}
		id = canonicalChannel(page)
		if id == "" {
			return "", fmt.Errorf("cannot resolve %s", handle)
		}
	} else if !channelID.MatchString(id) {
		return source, nil
	}
	// YouTube's UULF playlist contains long-form uploads only.
	return "https://www.youtube.com/feeds/videos.xml?playlist_id=UULF" + id[2:], nil
}

type entry struct {
	link string
	date time.Time
}

type item struct {
	Base  string `xml:"http://www.w3.org/XML/1998/namespace base,attr"`
	Links []struct {
		Base string `xml:"http://www.w3.org/XML/1998/namespace base,attr"`
		Text string `xml:",chardata"`
		Href string `xml:"href,attr"`
		Rel  string `xml:"rel,attr"`
	} `xml:"link"`
	PubDate   string `xml:"pubDate"`
	Published string `xml:"published"`
	Updated   string `xml:"updated"`
	Date      string `xml:"date"`
}

func (it item) timestamp() time.Time {
	for _, value := range []string{it.Published, it.PubDate, it.Date, it.Updated} {
		if value == "" {
			continue
		}
		value = strings.TrimSpace(value)
		if t, err := time.Parse(time.RFC3339, value); err == nil {
			return t
		}
		if t, err := mail.ParseDate(value); err == nil {
			return t
		}
	}
	return time.Time{}
}

func resolveLink(base *url.URL, refs ...string) *url.URL {
	for _, ref := range refs {
		if ref == "" {
			continue
		}
		u, err := base.Parse(ref)
		if err != nil {
			return nil
		}
		base = u
	}
	return base
}

func feedCharset(label string, input io.Reader) (io.Reader, error) {
	switch strings.ToLower(label) {
	case "us-ascii":
		return input, nil
	case "iso-8859-1", "iso8859-1", "latin1":
		data, err := io.ReadAll(input)
		if err != nil {
			return nil, err
		}
		var text strings.Builder
		text.Grow(len(data))
		for _, b := range data {
			text.WriteRune(rune(b))
		}
		return strings.NewReader(text.String()), nil
	default:
		return nil, fmt.Errorf("unsupported XML encoding %q", label)
	}
}

func fetch(source string) ([]entry, error) {
	address, err := feedURL(source)
	if err != nil {
		return nil, err
	}
	resp, err := get(address)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	var feed struct {
		XMLName xml.Name
		Base    string `xml:"http://www.w3.org/XML/1998/namespace base,attr"`
		RSS     []item `xml:"channel>item"`
		Atom    []item `xml:"entry"`
		RDF     []item `xml:"item"`
	}
	decoder := xml.NewDecoder(io.LimitReader(resp.Body, 16<<20))
	decoder.CharsetReader = feedCharset
	if err := decoder.Decode(&feed); err != nil {
		return nil, err
	}
	var items []item
	switch feed.XMLName.Local {
	case "rss":
		items = feed.RSS
	case "feed":
		items = feed.Atom
	case "RDF":
		items = feed.RDF
	default:
		return nil, fmt.Errorf("not an RSS or Atom feed")
	}
	base := resolveLink(resp.Request.URL, feed.Base)
	if base == nil {
		return nil, nil
	}
	var entries []entry
	for _, it := range items {
		if link := it.link(base); link != "" {
			entries = append(entries, entry{link, it.timestamp()})
		}
	}
	return entries, nil
}

func (it item) link(base *url.URL) string {
	for _, link := range it.Links {
		if link.Rel != "" && link.Rel != "alternate" {
			continue
		}
		raw := strings.TrimSpace(link.Href)
		if raw == "" {
			raw = strings.TrimSpace(link.Text)
		}
		if raw == "" {
			continue
		}
		u := resolveLink(base, it.Base, link.Base, raw)
		if u != nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https") {
			return u.String()
		}
	}
	return ""
}

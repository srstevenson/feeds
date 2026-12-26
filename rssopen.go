package main

import (
	"bytes"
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
	"syscall"
	"time"
	"unicode"
)

const defaultLimit = 10

func main() {
	os.Exit(cli(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func cli(args []string, in io.Reader, out, stderr io.Writer) int {
	command := "queue"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command, args = args[0], args[1:]
	}
	flags := flag.NewFlagSet("rssopen", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		_, _ = fmt.Fprintf(stderr, `Usage: rssopen [queue] [--limit n] [--plain]
       rssopen open [--limit n] [--plain]
       rssopen preview [--limit n] [--plain]
       rssopen add URL
       rssopen edit
       rssopen history
       rssopen prune
Feeds file: $XDG_CONFIG_HOME/rssopen/feeds or ~/.config/rssopen/feeds
  --limit n  maximum links to queue, open or preview (default %d)
  --plain    print URLs instead of clickable titles
`, defaultLimit)
	}
	limit := defaultLimit
	var plain bool
	if command == "queue" || command == "open" || command == "preview" {
		flags.BoolVar(&plain, "plain", false, "")
		flags.IntVar(&limit, "limit", defaultLimit, "")
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if limit < 1 {
		_, _ = fmt.Fprintln(stderr, "rssopen: --limit must be at least 1")
		return 2
	}
	wantArgs := 0
	if command == "add" {
		wantArgs = 1
	}
	if flags.NArg() != wantArgs {
		flags.Usage()
		return 2
	}
	if command == "queue" || command == "open" || command == "prune" {
		lock, err := lockHistory()
		if err != nil {
			_, _ = fmt.Fprintln(stderr, "rssopen:", err)
			return 1
		}
		defer closeQuietly(lock)
	}
	var err error
	switch command {
	case "prune":
		err = prune()
	case "add":
		err = addFeed(flags.Arg(0))
	case "history":
		var data []byte
		_, data, err = readHistory()
		if err == nil {
			_, err = out.Write(data)
		}
	case "edit":
		err = editFeeds()
	case "queue", "open", "preview":
		err = run(command, limit, !plain && useHyperlinks(out), in, out, stderr)
	default:
		flags.Usage()
		return 2
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "rssopen:", err)
		return 1
	}
	return 0
}

func closeQuietly(c io.Closer) {
	_ = c.Close()
}

func xdgPath(key, fallback, name string) (string, error) {
	dir := os.Getenv(key)
	if !filepath.IsAbs(dir) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, fallback)
	}
	return filepath.Join(dir, "rssopen", name), nil
}

func openFeeds() (*os.File, error) {
	path, err := xdgPath("XDG_CONFIG_HOME", ".config", "feeds")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	return os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0600)
}

func addFeed(source string) (err error) {
	u, err := url.Parse(source)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || strings.ContainsAny(source, " \t\r\n") {
		return fmt.Errorf("invalid feed URL: %q", source)
	}
	file, err := openFeeds()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	data, err := io.ReadAll(file)
	if err != nil {
		return err
	}
	disabled := false
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == source {
			return nil
		}
		if comment, ok := strings.CutPrefix(line, "#"); ok && strings.TrimSpace(comment) == source {
			disabled = true
		}
	}
	if disabled {
		return fmt.Errorf("%s is disabled in %s", source, file.Name())
	}
	return appendLine(file, data, source)
}

func appendLine(file *os.File, data []byte, line string) error {
	if len(data) > 0 && data[len(data)-1] != '\n' {
		line = "\n" + line
	}
	_, err := fmt.Fprintln(file, line)
	return err
}

func editFeeds() error {
	file, err := openFeeds()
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
	cmd := exec.Command(editor[0], append(editor[1:], file.Name())...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// Lock a separate file because prune replaces the history file by renaming it.
func lockHistory() (*os.File, error) {
	path, err := xdgPath("XDG_STATE_HOME", ".local/state", "seen.lock")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errors.New("history is in use; try again later")
		}
		return nil, err
	}
	return file, nil
}

func readHistory() (string, []byte, error) {
	path, err := xdgPath("XDG_STATE_HOME", ".local/state", "seen")
	if err != nil {
		return "", nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	return path, data, err
}

func readFeeds() (string, error) {
	path, err := xdgPath("XDG_CONFIG_HOME", ".config", "feeds")
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	return string(data), err
}

func useHyperlinks(out io.Writer) bool {
	file, ok := out.(*os.File)
	if !ok || os.Getenv("TERM") == "dumb" {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func run(command string, limit int, hyperlinks bool, in io.Reader, out, stderr io.Writer) (err error) {
	feeds, err := readFeeds()
	if err != nil {
		return err
	}
	seenPath, data, err := readHistory()
	if err != nil {
		return err
	}
	var file *os.File
	open := command != "preview"
	if open {
		file, err = os.OpenFile(seenPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, file.Close()) }()
	}
	entries, loaded, err := fetchFeeds(feeds)
	if err != nil {
		if loaded == 0 {
			return err
		}
		_, _ = fmt.Fprintln(stderr, "rssopen:", err)
	}
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	markSeen := func(link string) error {
		err := appendLine(file, data, link)
		data = nil
		return err
	}
	var selected []entry
	if command == "queue" {
		unseen := oldestUnseen(entries, data, len(entries))
		selected, err = buildQueue(unseen, limit, in, out, markSeen)
		if err != nil {
			return err
		}
	} else {
		selected = oldestUnseen(entries, data, limit)
	}
	failed := 0
	for i, article := range selected {
		if open && i > 0 {
			time.Sleep(time.Second)
		}
		if _, err := fmt.Fprintln(out, article.display(hyperlinks)); err != nil {
			return err
		}
		if !open {
			continue
		}
		link := article.link
		if err := exec.Command(opener, link).Run(); err != nil {
			failed++
			_, _ = fmt.Fprintf(stderr, "rssopen: opening %s: %v\n", link, err)
			continue
		}
		if err := markSeen(link); err != nil {
			return err
		}
	}
	if failed > 0 && failed == len(selected) {
		return errors.New("failed to open any links")
	}
	return nil
}

func fetchFeeds(feeds string) ([]entry, int, error) {
	var entries []entry
	var loaded int
	var errs []error
	for line := range strings.SplitSeq(feeds, "\n") {
		source := strings.TrimSpace(line)
		if source == "" || strings.HasPrefix(source, "#") {
			continue
		}
		items, err := fetch(source)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", source, err))
			continue
		}
		loaded++
		entries = append(entries, items...)
	}
	return entries, loaded, errors.Join(errs...)
}

func oldestUnseen(entries []entry, history []byte, limit int) []entry {
	seen := make(map[string]bool)
	for line := range strings.SplitSeq(string(history), "\n") {
		seen[line] = true
	}

	slices.SortStableFunc(entries, func(a, b entry) int { return a.date.Compare(b.date) })

	// A URL may appear in multiple feeds with different dates.
	selected := entries[:0]
	for _, item := range entries {
		if seen[item.link] {
			continue
		}
		seen[item.link] = true
		selected = append(selected, item)
		if len(selected) == limit {
			break
		}
	}
	return selected
}

func prune() error {
	path, data, err := readHistory()
	if err != nil || len(data) == 0 {
		return err
	}
	feeds, err := readFeeds()
	if err != nil {
		return err
	}
	entries, _, err := fetchFeeds(feeds)
	if err != nil {
		return fmt.Errorf("cannot prune: %w", err)
	}
	if len(entries) == 0 {
		return errors.New("cannot prune: no links found in enabled feeds")
	}
	current := make(map[string]bool, len(entries))
	for _, item := range entries {
		current[item.link] = true
	}
	var kept bytes.Buffer
	for line := range bytes.Lines(data) {
		if current[string(bytes.TrimSuffix(line, []byte("\n")))] {
			kept.Write(line)
		}
	}
	if kept.Len() == len(data) {
		return nil
	}
	file, err := os.CreateTemp(filepath.Dir(path), "seen-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	_, err = file.Write(kept.Bytes())
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	// Another run may have opened links while we were fetching feeds.
	latest, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(latest, data) {
		return errors.New("history changed during pruning; try again")
	}
	return os.Rename(file.Name(), path)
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

// YouTube's UULF playlists contain long-form uploads only.
const longFormPrefix = "UULF"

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
		defer closeQuietly(resp.Body)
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
	return "https://www.youtube.com/feeds/videos.xml?playlist_id=" + longFormPrefix + id[2:], nil
}

type entry struct {
	feedTitle string
	title     string
	link      string
	date      time.Time
	video     bool
	seconds   int
}

func cleanTitle(title string) string {
	words := strings.FieldsFunc(title, func(r rune) bool {
		return unicode.IsControl(r) || unicode.IsSpace(r)
	})
	return strings.Join(words, " ")
}

func (e entry) display(hyperlinks bool) string {
	if !hyperlinks {
		return e.link
	}
	title := cleanTitle(e.title)
	if title == "" {
		return e.link
	}
	prefix := cleanTitle(e.feedTitle)
	if prefix != "" {
		prefix += ": "
	}
	// Keep the feed title outside the OSC 8 hyperlink.
	return prefix + "\x1b]8;;" + e.link + "\x1b\\" + title + "\x1b]8;;\x1b\\"
}

type item struct {
	Title string `xml:"title"`
	Base  string `xml:"http://www.w3.org/XML/1998/namespace base,attr"`
	Links []struct {
		Base string `xml:"http://www.w3.org/XML/1998/namespace base,attr"`
		Text string `xml:",chardata"`
		Href string `xml:"href,attr"`
		Rel  string `xml:"rel,attr"`
	} `xml:"link"`
	Media mediaContent `xml:"http://search.yahoo.com/mrss/ content"`
	Group struct {
		Media mediaContent `xml:"http://search.yahoo.com/mrss/ content"`
	} `xml:"http://search.yahoo.com/mrss/ group"`
	Duration  string `xml:"duration"`
	Enclosure struct {
		Type string `xml:"type,attr"`
	} `xml:"enclosure"`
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
	defer closeQuietly(resp.Body)
	var feed struct {
		XMLName    xml.Name
		Title      string `xml:"title"`
		Author     string `xml:"author>name"`
		PlaylistID string `xml:"http://www.youtube.com/xml/schemas/2015 playlistId"`
		Base       string `xml:"http://www.w3.org/XML/1998/namespace base,attr"`
		Channel    struct {
			Title string `xml:"title"`
			Base  string `xml:"http://www.w3.org/XML/1998/namespace base,attr"`
			Items []item `xml:"item"`
		} `xml:"channel"`
		Atom []item `xml:"entry"`
		RDF  []item `xml:"item"`
	}
	decoder := xml.NewDecoder(io.LimitReader(resp.Body, 16<<20))
	decoder.CharsetReader = feedCharset
	if err := decoder.Decode(&feed); err != nil {
		return nil, err
	}
	feedTitle := feed.Channel.Title
	var channelBase string
	var items []item
	switch feed.XMLName.Local {
	case "rss":
		channelBase = feed.Channel.Base
		items = feed.Channel.Items
	case "feed":
		feedTitle = feed.Title
		if strings.HasPrefix(feed.PlaylistID, longFormPrefix) {
			feedTitle = cmp.Or(strings.TrimSpace(feed.Author), feed.Title)
		}
		items = feed.Atom
	case "RDF":
		items = feed.RDF
	default:
		return nil, fmt.Errorf("not an RSS or Atom feed")
	}
	base := resolveLink(resp.Request.URL, feed.Base, channelBase)
	if base == nil {
		return nil, errors.New("invalid xml:base in feed or channel")
	}
	var entries []entry
	for _, it := range items {
		if link := it.link(base); link != nil {
			video, seconds := it.mediaInfo(link.Hostname())
			entries = append(entries, entry{
				feedTitle: feedTitle, title: it.Title, link: link.String(), date: it.timestamp(),
				video: video, seconds: seconds,
			})
		}
	}
	return entries, nil
}

func (it item) link(base *url.URL) *url.URL {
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
			return u
		}
	}
	return nil
}

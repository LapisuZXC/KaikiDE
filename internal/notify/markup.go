package notify

import (
	"errors"
	"fmt"
	"html"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// maxAutoLinks bounds the links made of a body's bare URLs and paths: each
// repeats its text, and a sender decides how many there are.
const maxAutoLinks = 100

var (
	// bodyTokenRe finds a tag, an entity or a line break; the rest is text. An
	// attribute's quoted value may hold a ">".
	bodyTokenRe = regexp.MustCompile(`<(/?)([a-zA-Z][a-zA-Z0-9]*)((?:[\s/](?:[^<>"']|"[^"]*"|'[^']*')*)?)>|&(?:#[0-9]+|#[xX][0-9a-fA-F]+|[a-zA-Z][a-zA-Z0-9]*);|\r?\n`)
	hrefRe      = regexp.MustCompile(`(?i)(?:^|[\s/"'])href\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"']+))`)
	// autoLinkRe finds a bare URL, or an absolute path after a space or "(".
	autoLinkRe = regexp.MustCompile(`(https?://[^\s<>"]+)|(^|[\s(])(/(?:[\w.\-@+]+/)*[\w.\-@+]+)`)
	// droppedTagRe matches the HTML tags outside the specification that senders
	// do use. They go and their text stays. Anything else in angle brackets,
	// such as List<String>, is text the sender did not escape.
	droppedTagRe = regexp.MustCompile(`^(?:img|span|font|div|p|strong|em|s|strike|del|ins|tt|code|pre|small|big|sub|sup` +
		`|center|blockquote|hr|ul|ol|li|dl|dt|dd|h[1-6]|table|thead|tbody|tr|td|th` +
		`|html|head|title|body|meta|link|style|script|svg|video|audio|iframe|object|embed)$`)
	// launcherRe matches files whose usual program runs them, executable or not.
	launcherRe = regexp.MustCompile(`(?i)\.(?:desktop|appimage|run|sh|bash|zsh|fish|csh|py|pl|rb|jar|jnlp` +
		`|exe|msi|bat|cmd|com|ps1|vbs|lnk|flatpakref|flatpakrepo)$`)
)

// BodyHTML turns a notification body into rich text the shell can show as it
// is. Of the sender's markup it keeps what the specification allows (<b>, <i>,
// <u> and <a href> to a web page, a mail address or a local file); images and
// every other tag and attribute go. Entities stay what they are, and a "&" or
// "<" the sender did not escape is taken as text, so both kinds of sender
// read right. Bare URLs and absolute paths become links.
//
// It is empty for a body without any of that, which is its own plain text.
func BodyHTML(body string) string {
	w := bodyWriter{}
	at := 0
	for _, m := range bodyTokenRe.FindAllStringSubmatchIndex(body, -1) {
		w.text.WriteString(body[at:m[0]])
		at = m[1]
		token := body[m[0]:m[1]]
		switch {
		case m[4] >= 0:
			w.tag(token, strings.ToLower(body[m[4]:m[5]]), body[m[6]:m[7]], m[2] != m[3])
		case token[0] == '&':
			// An unknown name comes back unchanged and is text, too.
			w.text.WriteString(html.UnescapeString(token))
			w.rich = true
		default:
			w.lineBreak()
		}
	}
	w.text.WriteString(body[at:])
	w.flush()
	w.closeTo(0)
	if !w.rich {
		return ""
	}
	return w.out.String()
}

type bodyWriter struct {
	out strings.Builder
	// text is decoded text not written yet: entities do not end a URL.
	text  strings.Builder
	open  []string
	links int
	// rich is set once the result says more than the body escaped as it is.
	rich bool
}

func (w *bodyWriter) tag(token, name, attrs string, closing bool) {
	switch {
	case name == "br":
		w.rich = true
		w.lineBreak()
	case name == "b" || name == "i" || name == "u" || name == "a":
		w.rich = true
		w.flush()
		if closing {
			if i := slices.Index(w.open, name); i >= 0 {
				w.closeTo(i)
			}
			return
		}
		w.openTag(name, attrs)
	case droppedTagRe.MatchString(name):
		w.rich = true
	default:
		w.text.WriteString(token)
	}
}

func (w *bodyWriter) openTag(name, attrs string) {
	if name != "a" {
		if !slices.Contains(w.open, name) {
			w.out.WriteString("<" + name + ">")
			w.open = append(w.open, name)
		}
		return
	}
	m := hrefRe.FindStringSubmatch(attrs)
	if m == nil || slices.Contains(w.open, "a") {
		return
	}
	if href, ok := safeLink(html.UnescapeString(m[1] + m[2] + m[3])); ok {
		w.out.WriteString(`<a href="` + html.EscapeString(href) + `">`)
		w.open = append(w.open, "a")
	}
}

// closeTo closes the open tags from the innermost down to index i.
func (w *bodyWriter) closeTo(i int) {
	for len(w.open) > i {
		last := len(w.open) - 1
		w.out.WriteString("</" + w.open[last] + ">")
		w.open = w.open[:last]
	}
}

func (w *bodyWriter) lineBreak() {
	w.flush()
	w.out.WriteString("<br>")
}

// flush writes the pending text, escaped, with its URLs and paths as links.
func (w *bodyWriter) flush() {
	text := w.text.String()
	w.text.Reset()
	at := 0
	if !slices.Contains(w.open, "a") {
		for _, m := range autoLinkRe.FindAllStringSubmatchIndex(text, maxAutoLinks-w.links) {
			start, end, scheme := m[2], m[3], ""
			if start < 0 {
				start, end, scheme = m[6], m[7], "file://"
			}
			href, ok := safeLink(scheme + text[start:end])
			if !ok {
				continue
			}
			label := html.EscapeString(text[start:end])
			w.out.WriteString(html.EscapeString(text[at:start]) + `<a href="` + html.EscapeString(href) + `">` + label + "</a>")
			at = end
			w.links++
			w.rich = true
		}
	}
	w.out.WriteString(html.EscapeString(text[at:]))
}

// safeLink reports whether a link may be shown, and its target as the shell
// gets it. Web pages, mail addresses and local files open in the program the
// user chose for them; any other scheme can start something else.
func safeLink(raw string) (string, bool) {
	link := strings.ReplaceAll(strings.TrimSpace(raw), " ", "%20")
	if strings.ContainsFunc(link, func(r rune) bool { return r < 0x20 || r == 0x7f || r == '\\' }) {
		return "", false
	}
	u, err := url.Parse(link)
	if err != nil {
		return "", false
	}
	switch u.Scheme {
	case "http", "https":
		return link, u.Host != ""
	case "mailto":
		return link, u.Opaque != ""
	case "file":
		return link, isLocalFile(u)
	default:
		return "", false
	}
}

func isLocalFile(u *url.URL) bool {
	return u.Scheme == "file" && (u.Host == "" || u.Host == "localhost") && filepath.IsAbs(u.Path)
}

// ErrBadLink is a link that is not to a local file that can be opened.
var ErrBadLink = errors.New("not a link to a local file")

// LinkedFile returns what to open for a file:// link in a notification. A
// click on a sender's text must not start a program, so a launcher or an
// executable gives the folder it is in. The path has its symlinks resolved:
// what was checked is what opens.
func LinkedFile(link string) (string, error) {
	u, err := url.Parse(strings.ReplaceAll(link, " ", "%20"))
	if err != nil || !isLocalFile(u) {
		return "", fmt.Errorf("%w: %q", ErrBadLink, link)
	}
	path, err := filepath.EvalSymlinks(u.Path)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrBadLink, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrBadLink, err)
	}
	switch {
	case info.IsDir():
		return path, nil
	case !info.Mode().IsRegular():
		return "", fmt.Errorf("%w: %s is not a regular file", ErrBadLink, path)
	case info.Mode()&fs.FileMode(0o111) != 0 || launcherRe.MatchString(path):
		return filepath.Dir(path), nil
	default:
		return path, nil
	}
}

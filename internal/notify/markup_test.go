package notify_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
)

func TestBodyHTMLKeepsOnlyTheSpecificationsMarkup(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct{ body, want string }{
		// Senders that escape, as body-markup asks.
		"escaped text":     {`Tom &amp; Jerry: 1 &lt; 2`, `Tom &amp; Jerry: 1 &lt; 2`},
		"escaped tag":      {`use &lt;b&gt; here`, `use &lt;b&gt; here`},
		"escaped twice":    {`&amp;lt;`, `&amp;lt;`},
		"numeric entities": {`it&#39;s &#x43;`, `it&#39;s C`},
		"spec markup":      {`<b>a</b> <i>b</i> <U>c</U>`, `<b>a</b> <i>b</i> <u>c</u>`},
		"attributes go":    {`<b style="font-size:90px" onclick='x'>a</b>`, `<b>a</b>`},
		"line breaks":      {"<b>a</b>\nb\r\nc<br/>d", `<b>a</b><br>b<br>c<br>d`},
		// Senders that do not escape.
		"bare characters":    {`Tom & Jerry: 1 < 2 > 0 "q"`, ``},
		"code":               {`List<String> x <foo@bar.org>`, ``},
		"not an entity":      {`?a=1&copy=2 &bogus;`, `?a=1&amp;copy=2 &amp;bogus;`},
		"code beside a link": {`List<String> https://a.org`, `List&lt;String&gt; <a href="https://a.org">https://a.org</a>`},
		"cut tag":            {`<b>a <a href="https://exam`, `<b>a &lt;a href=&#34;<a href="https://exam">https://exam</a></b>`},
		// What a sender may not do.
		"image":               {`a<img src="http://host/p.png">b`, `ab`},
		"image, quoted >":     {`a<img alt=">" src='http://host/p.png'/>b`, `ab`},
		"other html":          {`<div><font size="9">a</font><table><tr><td>b</div>`, `ab`},
		"style":               {`<style>a{}</style><script>x()</script>`, `a{}x()`},
		"nesting is repaired": {`<b><i>a</b>b</i></u>c<u>d`, `<b><i>a</i></b>bc<u>d</u>`},
		// Links.
		"web link":           {`<a href="https://example.org/?a=1&amp;b=2">go</a>`, `<a href="https://example.org/?a=1&amp;b=2">go</a>`},
		"mail link":          {`<a class=x href=mailto:a@b.org>go</a>`, `<a href="mailto:a@b.org">go</a>`},
		"file link":          {`<a href="file:///tmp/a b.png">go</a>`, `<a href="file:///tmp/a%20b.png">go</a>`},
		"script link":        {`<a href="javascript:alert(1)">go</a>!`, `go!`},
		"encoded scheme":     {`<a href="java&#x73;cript:x">go</a>`, `go`},
		"broken scheme":      {"<a href=\"ht\ttps://x\">go</a>", `go`},
		"other schemes":      {`<a href="smb://h/x">a</a><a href="steam://run/1">b</a><a href="//h/x">c</a><a href="x">d</a>`, `abcd`},
		"file on a host":     {`<a href="file://host/share/x">go</a>`, `go`},
		"link in a link":     {`<a href="https://a.org">x https://b.org <a href="https://c.org">y</a></a>`, `<a href="https://a.org">x https://b.org y</a>`},
		"refused, with url":  {`<a href="data:text/html,x">https://b.org</a>`, `<a href="https://b.org">https://b.org</a>`},
		"attribute breakout": {`<a href='https://a.org/"><img src=x>'>go</a>`, `<a href="https://a.org/&#34;&gt;&lt;img%20src=x&gt;">go</a>`},
		// Bare URLs and paths open on click, also beside markup.
		"bare url":         {`see https://a.org/?x=1&y=2 now`, `see <a href="https://a.org/?x=1&amp;y=2">https://a.org/?x=1&amp;y=2</a> now`},
		"escaped bare url": {`https://a.org/?x=1&amp;y=2`, `<a href="https://a.org/?x=1&amp;y=2">https://a.org/?x=1&amp;y=2</a>`},
		"path":             {`Saved (/tmp/shot-1.png)`, `Saved (<a href="file:///tmp/shot-1.png">/tmp/shot-1.png</a>)`},
		"path in markup":   {"<i>Saved</i>\n/tmp/a.png", `<i>Saved</i><br><a href="file:///tmp/a.png">/tmp/a.png</a>`},
		"not a path":       {`1/2 and a/b`, ``},
		// Without markup, entities or links the body says it all.
		"plain": {"hello\nworld", ``},
		"empty": {``, ``},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := notify.BodyHTML(tc.body); got != tc.want {
				t.Errorf("BodyHTML(%q)\n got %q\nwant %q", tc.body, got, tc.want)
			}
		})
	}
}

func TestBodyHTMLIsBounded(t *testing.T) {
	t.Parallel()

	html := notify.BodyHTML(strings.Repeat("/a ", 5000))
	if n := strings.Count(html, "<a "); n != 100 {
		t.Errorf("links = %d, want 100", n)
	}
}

func TestNotificationsCarryTheirSafeBody(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	s := notify.NewStore(func() time.Time { return now })
	n := s.Notify(notify.Incoming{AppName: "a", Body: `<b>x</b><img src="http://h/p">`}).Notification
	if n.Body != `<b>x</b><img src="http://h/p">` || n.BodyHTML != "<b>x</b>" {
		t.Errorf("notification = body %q, html %q", n.Body, n.BodyHTML)
	}

	// The history file keeps the body as sent, so what is allowed is decided
	// anew when it is read, also for a file an earlier version wrote.
	raw, err := notify.EncodeHistory(s.State().History, now)
	if err != nil {
		t.Fatalf("EncodeHistory: %v", err)
	}
	back, err := notify.DecodeHistory(raw, now)
	if err != nil || len(back) != 1 || back[0].BodyHTML != "<b>x</b>" {
		t.Errorf("restored = (%+v, %v)", back, err)
	}
	wire, _ := json.Marshal(n)
	if !strings.Contains(string(wire), `"body_html":"\u003cb\u003ex\u003c/b\u003e"`) {
		t.Errorf("wire = %s", wire)
	}
}

func TestLinkedFileNeverRunsAProgram(t *testing.T) {
	t.Parallel()

	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write := func(name string, mode os.FileMode) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p, mode); err != nil {
			t.Fatal(err)
		}
		return p
	}
	shot := write("my shot.png", 0o600)
	write("run", 0o700)
	write("x.desktop", 0o600)
	write("Setup.EXE", 0o600)
	if err := os.Symlink(filepath.Join(dir, "x.desktop"), filepath.Join(dir, "photo.png")); err != nil {
		t.Fatal(err)
	}

	for link, want := range map[string]string{
		"file://" + dir + "/my%20shot.png":        shot,
		"file://localhost" + dir + "/my shot.png": shot,
		"file://" + dir: dir,
		// A program, or a file that starts one, opens its folder instead.
		"file://" + dir + "/run":       dir,
		"file://" + dir + "/x.desktop": dir,
		"file://" + dir + "/Setup.EXE": dir,
		"file://" + dir + "/photo.png": dir,
	} {
		if got, err := notify.LinkedFile(link); err != nil || got != want {
			t.Errorf("LinkedFile(%q) = (%q, %v), want %q", link, got, err, want)
		}
	}
	for _, link := range []string{"", "https://a.org/", "file://host" + shot, "file:relative", shot, "file://" + dir + "/gone", "file:///dev/null"} {
		if got, err := notify.LinkedFile(link); err == nil {
			t.Errorf("LinkedFile(%q) = %q, want an error", link, got)
		}
	}
}

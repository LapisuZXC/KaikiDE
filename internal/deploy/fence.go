package deploy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// fence is one block KaikiDE keeps between two marker lines of a file that is
// otherwise the user's.
type fence struct {
	path       string
	begin, end string
	// created is what the file starts with when KaikiDE creates it.
	created string
}

func (s *Service) bashrcFence() fence {
	return fence{path: filepath.Join(s.deps.HomeDir, ".bashrc"), begin: shellBeginMark, end: shellEndMark}
}

func (s *Service) bashProfileFence() fence {
	return fence{path: filepath.Join(s.deps.HomeDir, ".bash_profile"), begin: uwsmBeginMark, end: uwsmEndMark, created: bashProfileHandover}
}

// span is a block's place in the file, markers included.
type span struct{ start, end int }

// find returns the blocks in content. A begin marker without its end marker,
// or the reverse, is an error that names the line: where such a block ends is
// a guess, and a wrong guess takes the user's lines with it.
func (f fence) find(content string) ([]span, error) {
	var (
		blocks         []span
		open           = -1
		openLine, line int
		offset         int
	)
	for text := range strings.SplitAfterSeq(content, "\n") {
		line++
		if i := strings.Index(text, f.begin); i >= 0 {
			if open >= 0 {
				return nil, f.damaged(openLine, f.begin, f.end)
			}
			open, openLine = offset+i, line
		}
		if i := strings.Index(text, f.end); i >= 0 {
			if open < 0 {
				return nil, f.damaged(line, f.end, f.begin)
			}
			blocks = append(blocks, span{open, offset + i + len(f.end)})
			open = -1
		}
		offset += len(text)
	}
	if open >= 0 {
		return nil, f.damaged(openLine, f.begin, f.end)
	}
	return blocks, nil
}

func (f fence) damaged(line int, have, missing string) error {
	return fmt.Errorf("%w: %s:%d has %q without its %q line; put the missing line back or delete the rest of the block, then run this again (nothing was changed)",
		ErrDamagedFence, f.path, line, have, missing)
}

// upsert replaces the block in content, or appends it when there is none.
func (f fence) upsert(content, block string) (string, error) {
	blocks, err := f.find(content)
	if err != nil {
		return "", err
	}
	if len(blocks) > 0 {
		return content[:blocks[0].start] + block + content[blocks[0].end:], nil
	}
	var b strings.Builder
	b.WriteString(content)
	if content != "" && !strings.HasSuffix(content, "\n") {
		b.WriteByte('\n')
	}
	if strings.TrimSpace(content) != "" {
		b.WriteByte('\n')
	}
	b.WriteString(block)
	b.WriteByte('\n')
	return b.String(), nil
}

// strip is the inverse of upsert: it takes every block out of content, with the
// newline after it and the blank line upsert put before it.
func (f fence) strip(content string) (string, error) {
	blocks, err := f.find(content)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	from := 0
	for _, block := range blocks {
		before := content[from:block.start]
		if strings.HasSuffix(before, "\n\n") {
			before = before[:len(before)-1]
		}
		b.WriteString(before)
		from = block.end
		if strings.HasPrefix(content[from:], "\n") {
			from++
		}
	}
	b.WriteString(content[from:])
	return b.String(), nil
}

// read returns the file's content, "" and false when there is no file.
func (f fence) read() (content string, exists bool, err error) {
	raw, err := os.ReadFile(filepath.Clean(f.path))
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read %s: %w", f.path, err)
	}
	return string(raw), true, nil
}

// checkFences refuses a run that would edit a file with a damaged block, before
// the run writes anything.
func (s *Service) checkFences(opts ApplyOptions) error {
	var fences []fence
	if opts.Shell {
		fences = append(fences, s.bashrcFence())
	}
	if opts.Autostart {
		fences = append(fences, s.bashProfileFence())
	}
	for _, f := range fences {
		content, _, err := f.read()
		if err != nil {
			return err
		}
		if _, err := f.find(content); err != nil {
			return err
		}
	}
	return nil
}

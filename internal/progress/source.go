package progress

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	logTailBytes = 64 << 10

	donePlaceholder  = "{done}"
	totalPlaceholder = "{total}"
	numberPattern    = `\d[\d,]*(?:\.\d+)?`
)

type Source struct {
	LogPath string `json:"logPath,omitempty" jsonschema:"absolute path of a log to read with format"`
	Format  string `json:"format,omitempty" jsonschema:"text of a progress line in the log, with {done} and optional {total} in place of the numbers, such as: processed {done}/{total} files"`
	SizeOf  string `json:"sizeOf,omitempty" jsonschema:"absolute path of a file whose size is the progress"`
}

type sampler func() (Update, error)

func (s Source) sampler() (sampler, error) {
	switch {
	case s.SizeOf != "" && (s.LogPath != "" || s.Format != ""):
		return nil, errors.New("use sizeOf, or logPath with format, but not both")
	case s.SizeOf != "":
		return sizeSampler(s.SizeOf)
	case s.LogPath != "" && s.Format != "":
		return logSampler(s.LogPath, s.Format)
	case s.LogPath != "" || s.Format != "":
		return nil, errors.New("logPath and format must be used together")
	default:
		return nil, nil
	}
}

func sizeSampler(path string) (sampler, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("sizeOf must be an absolute path")
	}
	return func() (Update, error) {
		info, err := os.Stat(path)
		if err != nil {
			return Update{}, err
		}
		size := float64(info.Size())
		return Update{Done: &size}, nil
	}, nil
}

func logSampler(path, format string) (sampler, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("logPath must be an absolute path")
	}
	if !strings.Contains(format, donePlaceholder) {
		return nil, errors.New("format must contain " + donePlaceholder)
	}
	pattern, err := regexp.Compile(strings.NewReplacer(
		regexp.QuoteMeta(donePlaceholder), `(?P<done>`+numberPattern+`)`,
		regexp.QuoteMeta(totalPlaceholder), `(?P<total>`+numberPattern+`)`,
	).Replace(regexp.QuoteMeta(format)))
	if err != nil {
		return nil, err
	}
	return func() (Update, error) {
		text, err := readTail(path)
		if err != nil {
			return Update{}, err
		}
		return parseLog(text, pattern), nil
	}, nil
}

func parseLog(text string, pattern *regexp.Regexp) Update {
	lines := strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' })
	if len(lines) == 0 {
		return Update{}
	}
	update := Update{LastLine: lines[len(lines)-1]}
	matches := pattern.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return update
	}
	latest := matches[len(matches)-1]
	number := func(group string) *float64 {
		i := pattern.SubexpIndex(group)
		if i < 0 {
			return nil
		}
		value, err := strconv.ParseFloat(strings.ReplaceAll(latest[i], ",", ""), 64)
		if err != nil {
			return nil
		}
		return &value
	}
	update.Done, update.Total = number("done"), number("total")
	return update
}

func readTail(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	data, err := io.ReadAll(io.NewSectionReader(file, max(0, info.Size()-logTailBytes), logTailBytes))
	return string(data), err
}

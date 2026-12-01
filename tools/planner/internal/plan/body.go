package plan

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

type bodyParts struct {
	front, text, log string
}

func readBodyParts(path string) (bodyParts, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return bodyParts{}, err
	}
	content := string(data)
	_, body, _, err := splitFrontMatter(content)
	if err != nil {
		return bodyParts{}, fmt.Errorf("%s: %w", path, err)
	}
	parts := bodyParts{front: content[:len(content)-len(body)], text: body}
	lines := strings.SplitAfter(body, "\n")
	start, _, _ := findLogSection(lines, 0)
	if start >= 0 {
		parts.log = strings.Join(lines[start:], "")
		parts.text = body[:len(body)-len(parts.log)]
	}
	return parts, nil
}

func ReadBody(path string) (string, error) {
	parts, err := readBodyParts(path)
	return parts.text, err
}

func ReplaceBody(path, replacement string) error {
	parts, err := readBodyParts(path)
	if err != nil {
		return err
	}
	if _, err := DecodeFrontMatter([]byte(parts.front)); err != nil {
		return fmt.Errorf("%s: cannot replace body without decodable front matter: %w", path, err)
	}
	if replacement == "" && parts.text != "" {
		return errors.New("empty replacement would erase the plan body")
	}
	start, _, unclosed := findLogSection(strings.SplitAfter(replacement, "\n"), 0)
	if start >= 0 {
		return errors.New("replacement contains a Progress log heading")
	}
	if unclosed && parts.log != "" {
		return errors.New("an unclosed code fence would hide the existing Progress log")
	}
	eol := lineEnding(strings.SplitAfterN(parts.front, "\n", 2))
	if parts.log != "" && replacement != "" && !strings.HasSuffix(replacement, "\n") {
		replacement += eol
	}
	if replacement == parts.text {
		return nil
	}
	original := []byte(parts.front + parts.text + parts.log)
	if !strings.HasSuffix(parts.front, "\n") {
		parts.front += eol
	}
	return writePlanFile(path, original, []byte(parts.front+replacement+parts.log))
}

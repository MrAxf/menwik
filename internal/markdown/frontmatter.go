package markdown

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"
)

// Doc is a Markdown file split into its YAML front matter and its body.
type Doc struct {
	Title string // "" if the front matter has none
	Tags  []string
	Body  string
	// Meta is the whole front matter mapping, or nil. RenderDoc keeps its
	// other keys.
	Meta *yaml.Node
}

const fence = "---\n"

// ParseDoc parses a Markdown file. A byte order mark is dropped, CRLF line
// breaks become LF, and one blank line after the front matter is not part of
// the body. A leading --- that does not enclose a YAML mapping is body.
func ParseDoc(data []byte) (Doc, error) {
	if !utf8.Valid(data) {
		return Doc{}, errors.New("not UTF-8 text")
	}
	s := NormalizeNewlines(strings.TrimPrefix(string(data), "\ufeff"))
	rest, ok := strings.CutPrefix(s, fence)
	if !ok {
		return Doc{Body: s}, nil
	}
	var head, body string
	if i := strings.Index("\n"+rest, "\n"+fence); i >= 0 {
		head, body = rest[:i], rest[i+len(fence):]
	} else if h, ok := strings.CutSuffix("\n"+rest, "\n---"); ok {
		head = strings.TrimPrefix(h, "\n")
	} else {
		return Doc{Body: s}, nil
	}
	var node yaml.Node
	if err := yaml.Unmarshal([]byte(head), &node); err != nil {
		return Doc{}, fmt.Errorf("front matter: %w", err)
	}
	if node.Kind != yaml.DocumentNode || len(node.Content) != 1 || node.Content[0].Kind != yaml.MappingNode {
		return Doc{Body: s}, nil
	}
	d := Doc{Meta: node.Content[0], Body: strings.TrimPrefix(body, "\n")}
	if n := metaValue(d.Meta, "title"); n != nil && n.Tag != "!!null" {
		if n.Kind != yaml.ScalarNode {
			return Doc{}, errors.New("front matter: title is not a text")
		}
		d.Title = strings.TrimSpace(n.Value)
	}
	if n := metaValue(d.Meta, "tags"); n != nil && n.Tag != "!!null" {
		switch n.Kind {
		case yaml.ScalarNode:
			d.Tags = strings.Split(n.Value, ",")
		case yaml.SequenceNode:
			for _, t := range n.Content {
				if t.Kind != yaml.ScalarNode {
					return Doc{}, errors.New("front matter: tags is not a list of texts")
				}
				d.Tags = append(d.Tags, t.Value)
			}
		default:
			return Doc{}, errors.New("front matter: tags is not a list of texts")
		}
	}
	return d, nil
}

// RenderDoc is the inverse of ParseDoc: the title and tags of d replace the
// ones in d.Meta, whose other keys are kept.
func RenderDoc(d Doc) (string, error) {
	meta := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	if d.Meta != nil {
		c := *d.Meta
		c.Content = append([]*yaml.Node(nil), d.Meta.Content...)
		meta = &c
	}
	setMeta(meta, "title", scalar(d.Title))
	var tags *yaml.Node
	if len(d.Tags) > 0 {
		tags = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Style: yaml.FlowStyle}
		for _, t := range d.Tags {
			tags.Content = append(tags.Content, scalar(t))
		}
	}
	setMeta(meta, "tags", tags)
	head, err := yaml.Marshal(meta)
	if err != nil {
		return "", err
	}
	return fence + string(head) + fence + "\n" + d.Body, nil
}

func scalar(s string) *yaml.Node {
	n := &yaml.Node{}
	n.SetString(s)
	if strings.Contains(s, "\n") {
		n.Style = yaml.DoubleQuotedStyle
	}
	return n
}

func metaValue(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			v := m.Content[i+1]
			if v.Kind == yaml.AliasNode {
				v = v.Alias
			}
			return v
		}
	}
	return nil
}

// setMeta sets key to v, or removes it when v is nil.
func setMeta(m *yaml.Node, key string, v *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value != key {
			continue
		}
		if v == nil {
			m.Content = append(m.Content[:i:i], m.Content[i+2:]...)
		} else {
			m.Content[i+1] = v
		}
		return
	}
	if v != nil {
		m.Content = append(m.Content, scalar(key), v)
	}
}

// NormalizeNewlines turns CRLF line breaks into LF.
func NormalizeNewlines(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

// FirstHeading returns the text of the first level 1 heading ("# Text")
// outside code blocks, or "".
func FirstHeading(content string) string {
	inFence := ""
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimLeft(line, " ")
		switch {
		case inFence != "":
			if strings.HasPrefix(trimmed, inFence) {
				inFence = ""
			}
		case strings.HasPrefix(trimmed, "```"), strings.HasPrefix(trimmed, "~~~"):
			inFence = trimmed[:3]
		case strings.HasPrefix(line, "# "):
			text := strings.TrimSpace(line[2:])
			if t := strings.TrimRight(text, "#"); t == "" || strings.HasSuffix(t, " ") {
				text = strings.TrimSpace(t) // closing #s
			}
			if text != "" {
				return text
			}
		}
	}
	return ""
}

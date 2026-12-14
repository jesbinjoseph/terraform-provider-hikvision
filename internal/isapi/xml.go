package isapi

import (
	"fmt"
	"strings"

	"github.com/beevik/etree"
)

// Paths are slash-separated element names relative to a document's root
// element, e.g. "serverAddress/hostName". Namespaces are ignored: ISAPI
// documents use a default xmlns that differs between endpoints (hikvision.com
// vs isapi.org), and element names are unique enough without it.

// Find returns every element matching path below root.
func Find(root *etree.Element, path string) []*etree.Element {
	cur := []*etree.Element{root}
	for _, seg := range strings.Split(strings.Trim(path, "/"), "/") {
		var next []*etree.Element
		for _, e := range cur {
			for _, c := range e.ChildElements() {
				if c.Tag == seg {
					next = append(next, c)
				}
			}
		}
		if len(next) == 0 {
			return nil
		}
		cur = next
	}
	return cur
}

// Text returns the trimmed text of the first element matching path.
func Text(root *etree.Element, path string) (string, bool) {
	els := Find(root, path)
	if len(els) == 0 {
		return "", false
	}
	return strings.TrimSpace(els[0].Text()), true
}

// TextAll returns the common text of every element matching path. If they
// disagree it returns them joined with "|", so a plan shows the difference.
func TextAll(root *etree.Element, path string) (string, bool) {
	els := Find(root, path)
	if len(els) == 0 {
		return "", false
	}
	first := strings.TrimSpace(els[0].Text())
	seen := []string{first}
	for _, e := range els[1:] {
		t := strings.TrimSpace(e.Text())
		if t != first && !contains(seen, t) {
			seen = append(seen, t)
		}
	}
	return strings.Join(seen, "|"), true
}

// Ensure returns the first element matching path, creating any missing
// elements along the way.
func Ensure(root *etree.Element, path string) *etree.Element {
	cur := root
	for _, seg := range strings.Split(strings.Trim(path, "/"), "/") {
		var found *etree.Element
		for _, c := range cur.ChildElements() {
			if c.Tag == seg {
				found = c
				break
			}
		}
		if found == nil {
			found = cur.CreateElement(seg)
		}
		cur = found
	}
	return cur
}

// SetText sets the text of the element at path, creating it if needed.
func SetText(root *etree.Element, path, value string) {
	Ensure(root, path).SetText(value)
}

// SetTextAll sets the text of every element matching path. It fails if none
// match: "all" paths address repeated blocks that must already exist (for
// example the seven day-long blocks of a recording schedule).
func SetTextAll(root *etree.Element, path, value string) error {
	els := Find(root, path)
	if len(els) == 0 {
		return fmt.Errorf("no element matches %q", path)
	}
	for _, e := range els {
		e.SetText(value)
	}
	return nil
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

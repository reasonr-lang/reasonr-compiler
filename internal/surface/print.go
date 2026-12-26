package surface

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// WriteText prints the surface as a developer of an extension reads it: the
// declarations in the language's form, with their ## texts, without their
// bodies; a command's errors and the screens it is on as comments.
func WriteText(w io.Writer, s *Surface) error {
	var b strings.Builder
	if len(s.Roles) > 0 {
		for _, r := range s.Roles {
			fmt.Fprintf(&b, "role %s\n", r)
		}
		b.WriteString("\n")
	}
	for _, f := range s.Features {
		fmt.Fprintf(&b, "feature %s\n", f)
	}
	if len(s.Features) > 0 {
		b.WriteString("\n")
	}
	for _, t := range s.Types {
		doc(&b, "", t.Doc)
		switch t.Kind {
		case "enum":
			fmt.Fprintf(&b, "enum %s\n", t.Name)
			for _, v := range t.Values {
				fmt.Fprintf(&b, "  %s\n", v)
			}
		case "value":
			fmt.Fprintf(&b, "value %s\n", t.Name)
			for _, f := range t.Fields {
				fmt.Fprintf(&b, "  %s %s\n", f.Name, f.Type)
			}
			for _, m := range t.Methods {
				b.WriteString("\n")
				method(&b, m)
			}
		default:
			fmt.Fprintf(&b, "%s %s\n", t.Kind, t.Name)
			if t.ID != "" {
				fmt.Fprintf(&b, "  id %s\n", t.ID)
			}
			for _, f := range t.Fields {
				fmt.Fprintf(&b, "  %s %s\n", f.Name, f.Type)
			}
			for _, mc := range t.Machines {
				fmt.Fprintf(&b, "  # machine(%s): %s\n", mc.Field, strings.Join(mc.States, ", "))
			}
			for _, m := range t.Methods {
				b.WriteString("\n")
				method(&b, m)
			}
		}
		b.WriteString("\n")
	}
	for _, sc := range s.Screens {
		kind := "screen"
		if sc.Section {
			kind = "section"
		}
		var params []string
		for _, p := range sc.Params {
			params = append(params, p.Name+" "+p.Type)
		}
		head := kind + " " + sc.Name
		if len(params) > 0 {
			head += "(" + strings.Join(params, ", ") + ")"
		}
		if sc.Exported {
			head = "@exported\n" + head
		}
		b.WriteString(head)
		if len(sc.Slots) > 0 {
			fmt.Fprintf(&b, "  # slots: %s", strings.Join(sc.Slots, ", "))
		}
		b.WriteString("\n")
	}
	for _, a := range s.Apps {
		fmt.Fprintf(&b, "app %s\n", a)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func doc(b *strings.Builder, indent, text string) {
	if text == "" {
		return
	}
	for _, l := range strings.Split(text, "\n") {
		fmt.Fprintf(b, "%s## %s\n", indent, l)
	}
}

func method(b *strings.Builder, m Method) {
	doc(b, "  ", m.Doc)
	if len(m.Sorts) > 0 {
		fmt.Fprintf(b, "  @sorts(%s)\n", strings.Join(m.Sorts, ", "))
	}
	if m.When != "" {
		fmt.Fprintf(b, "  @when(%s)\n", m.When)
	}
	if m.Create {
		b.WriteString("  @create\n")
	}
	kw := m.Kind
	if m.Kind == "method" {
		kw = ""
	}
	head := "  " + kw
	if m.Access != "" {
		head += "(" + m.Access + ")"
	}
	if kw != "" {
		head += " "
	}
	var params []string
	for _, p := range m.Params {
		s := p.Name + " " + p.Type
		if p.Default {
			s += " = …"
		}
		params = append(params, s)
	}
	head += m.Name
	if len(params) > 0 || m.Kind == "command" || m.Kind == "query" || m.Kind == "method" {
		head += "(" + strings.Join(params, ", ") + ")"
	}
	if m.Result != "" {
		head += " " + m.Result
	}
	b.WriteString(head + "\n")
	if len(m.Errors) > 0 {
		fmt.Fprintf(b, "    # errors: %s\n", strings.Join(m.Errors, ", "))
	}
	if len(m.Screens) > 0 {
		fmt.Fprintf(b, "    # on screens: %s\n", strings.Join(m.Screens, ", "))
	}
}

// WriteJSON prints the surface as JSON: the form check --against-surface
// reads.
func WriteJSON(w io.Writer, s *Surface) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(s)
}

// Parse reads a surface's JSON (WriteJSON).
func Parse(data []byte) (*Surface, error) {
	s := &Surface{}
	if err := json.Unmarshal(data, s); err != nil {
		return nil, err
	}
	if s.Version != Version {
		return nil, fmt.Errorf("surface version %d, this compiler reads %d", s.Version, Version)
	}
	s.index()
	return s, nil
}

// index fills the items from the surface's lists (a surface read from JSON).
func (s *Surface) index() {
	s.items = map[string]bool{}
	for _, r := range s.Roles {
		s.items["role "+r] = true
	}
	for _, f := range s.Features {
		s.items["feature "+f] = true
	}
	for _, t := range s.Types {
		s.items[t.Name] = true
		for _, f := range t.Fields {
			s.items[t.Name+"."+f.Name] = true
		}
		for _, m := range t.Methods {
			s.items[t.Name+"."+m.Name] = true
		}
	}
	for _, sc := range s.Screens {
		s.items["screen "+sc.Name] = true
		for _, sl := range sc.Slots {
			s.items["slot "+sc.Name+"."+sl] = true
		}
	}
	for _, a := range s.Apps {
		s.items["app "+a] = true
	}
}

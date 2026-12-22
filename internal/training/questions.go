// Package training makes the knowledge check's questions from a model
// (compiler plan 0045, T2).
package training

import (
	"hash/fnv"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/reasonr-lang/reasonr-compiler/internal/model"
)

// Question is a question of a knowledge check, made from the model
// (compiler plan 0045, T2): its text, the choices, the right one and where
// in the model the answer comes from. reasonr training questions prints
// them; the Training module's exam asks them.
type Question struct {
	// Kind is what it asks: state (may an action run in a state), next (the
	// state after another), access (who may run an action).
	Kind    string   `json:"kind"`
	Text    string   `json:"text"`
	Choices []string `json:"choices"`
	// Answer is the index of the right choice.
	Answer int `json:"answer"`
	// From is the model's place of the answer: Context.Type.Command or the
	// machine's field, Context.Type.field.
	From string `json:"from"`
}

// Questions are a model's questions about the types of the bounded
// contexts named (all of the model's own, without any): its state
// machines' guards and moves, and who may run its public commands. The
// same model gives the same questions in the same order.
func Questions(s *model.Schema, contexts ...string) []Question {
	roles := map[string]bool{}
	var who []string
	for i := range s.Types {
		t := &s.Types[i]
		if t.Kind == model.TypeActor && t.Module == "" && !t.Virtual {
			who = append(who, t.Name)
		}
		for _, mi := range t.Methods {
			for _, a := range mi.Access {
				if a.Kind == model.AccessRole && !roles[a.Role] {
					roles[a.Role] = true
					who = append(who, a.Role)
				}
			}
		}
	}
	sort.Strings(who)
	var out []Question
	for i := range s.Types {
		t := &s.Types[i]
		if t.Module != "" || t.Virtual || !inContexts(t.Name, contexts) {
			continue
		}
		for _, mc := range t.Machines {
			out = append(out, stateQuestions(s, t, mc)...)
			out = append(out, nextQuestions(t, mc)...)
		}
		for _, mi := range t.Methods {
			if q, ok := accessQuestion(s, t, &mi, who); ok {
				out = append(out, q)
			}
		}
	}
	return out
}

func inContexts(name string, contexts []string) bool {
	if len(contexts) == 0 {
		return true
	}
	for _, c := range contexts {
		if strings.HasPrefix(name, c+".") {
			return true
		}
	}
	return false
}

// words writes a name as people read it: onBoard → on board.
func words(name string) string {
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		name = name[i+1:]
	}
	var b strings.Builder
	for i, r := range name {
		if unicode.IsUpper(r) {
			if i > 0 {
				b.WriteByte(' ')
			}
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// action is how people name a command: its documentation's first
// paragraph, its title, or its name in words.
func action(mi *model.MethodInfo) string {
	para := strings.SplitN(strings.TrimSpace(mi.Doc), "\n\n", 2)[0]
	if d := strings.Join(strings.Fields(para), " "); d != "" {
		return strings.TrimSuffix(d, ".")
	}
	if mi.Title != "" && !strings.Contains(mi.Title, "{") {
		return mi.Title
	}
	w := words(mi.Name)
	return strings.ToUpper(w[:1]) + w[1:]
}

// shuffle puts the right choice among the others by the question's text:
// the same question has the same order.
func shuffle(text string, right string, wrong []string) ([]string, int) {
	h := fnv.New32a()
	h.Write([]byte(text))
	choices := append([]string{}, wrong...)
	at := int(h.Sum32() % uint32(len(choices)+1))
	choices = slices.Insert(choices, at, right)
	return choices, at
}

func method(t *model.TypeInfo, name string) *model.MethodInfo {
	for i := range t.Methods {
		if t.Methods[i].Name == name {
			return &t.Methods[i]
		}
	}
	return nil
}

// states are a machine's states in the order its moves name them.
func states(mc model.MachineInfo) []string {
	var out []string
	for _, mv := range mc.Moves {
		for _, s := range []string{mv.From, mv.To} {
			if s != "" && !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
	}
	return out
}

// stateQuestions ask, for each guarded command, whether it runs in a state
// it admits and in one it refuses.
func stateQuestions(s *model.Schema, t *model.TypeInfo, mc model.MachineInfo) []Question {
	all := states(mc)
	var out []Question
	for _, g := range mc.Guards {
		mi := method(t, g.Command)
		if mi == nil || !mi.Public || mi.Generated || len(g.States) == 0 {
			continue
		}
		from := t.Name + "." + mi.Name
		ask := func(state string, yes bool) {
			text := "A " + words(t.Name) + " is " + words(state) + ". Can “" + action(mi) + "” be done?"
			right, wrong := "Yes", "No: it is refused in this state"
			if !yes {
				right, wrong = wrong, right
			}
			choices, at := shuffle(text, right, []string{wrong})
			out = append(out, Question{Kind: "state", Text: text, Choices: choices, Answer: at, From: from})
		}
		ask(g.States[0], true)
		for _, st := range all {
			if !slices.Contains(g.States, st) {
				ask(st, false)
				break
			}
		}
	}
	return out
}

// nextQuestions ask, for each state with a move, which state can follow it.
func nextQuestions(t *model.TypeInfo, mc model.MachineInfo) []Question {
	all := states(mc)
	var out []Question
	for _, from := range all {
		var next []string
		for _, mv := range mc.Moves {
			if mv.From == from && !slices.Contains(next, mv.To) {
				next = append(next, mv.To)
			}
		}
		if len(next) == 0 {
			continue
		}
		var wrong []string
		for _, st := range all {
			if st != from && !slices.Contains(next, st) && len(wrong) < 3 {
				wrong = append(wrong, words(st))
			}
		}
		if len(wrong) == 0 {
			continue
		}
		text := "A " + words(t.Name) + " is " + words(from) + ". Which can it be next?"
		choices, at := shuffle(text, words(next[0]), wrong)
		out = append(out, Question{Kind: "next", Text: text, Choices: choices, Answer: at, From: t.Name + "." + mc.Field})
	}
	return out
}

// accessQuestion asks who may run a public command open to a role or an
// actor; the other choices are the model's roles and actors that may not.
func accessQuestion(s *model.Schema, t *model.TypeInfo, mi *model.MethodInfo, who []string) (Question, bool) {
	if mi.Kind != model.MethodCommand || !mi.Public || mi.Generated || mi.MCPHidden {
		return Question{}, false
	}
	var may []string
	for _, a := range mi.Access {
		switch a.Kind {
		case model.AccessRole:
			may = append(may, a.Role)
		case model.AccessActor:
			if at := s.Type(a.Actor); at != nil {
				may = append(may, at.Name)
			}
		}
	}
	if len(may) == 0 {
		return Question{}, false
	}
	var wrong []string
	for _, w := range who {
		if !slices.Contains(may, w) && len(wrong) < 3 {
			wrong = append(wrong, w)
		}
	}
	if len(wrong) == 0 {
		return Question{}, false
	}
	text := "Who may “" + action(mi) + "”?"
	choices, at := shuffle(text, strings.Join(may, ", "), wrong)
	return Question{Kind: "access", Text: text, Choices: choices, Answer: at, From: t.Name + "." + mi.Name}, true
}

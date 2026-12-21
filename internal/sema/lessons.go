package sema

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/reasonr-lang/reasonr-compiler/internal/ast"
	"github.com/reasonr-lang/reasonr-compiler/internal/diag"
	"github.com/reasonr-lang/reasonr-compiler/internal/types"
)

var (
	textCourseFile   = "a course lies in a *.course.rr file"
	textCourseOnly   = "a *.course.rr file holds courses only: course \"Name\" (role) with its lessons' titles"
	textCourseRole   = "the course's role %s is neither a role nor an actor of the model"
	textCourseLesson = "no lesson %q: a lesson is a test marked @lesson(%q)"
	textLessonTwice  = "two lessons are titled %q"
	textLessonDemo   = "a demo scenario is not a lesson: mark a test @lesson"
)

// checkLessons checks the lessons and the courses (compiler plan 0045): a
// lesson's title is unique and each when step a person takes has its ##
// text (given is the data the lesson starts from, which the system makes); a
// course stands in a *.course.rr file, which holds only courses, names a
// role or an actor of the model (the drivers: Drivers.Driver) and lessons
// that exist.
func (c *checker) checkLessons(decls []ast.Decl) {
	lessons := map[string]*ast.BasicLit{}
	systems := map[string]bool{}
	for _, d := range decls {
		if e, ok := d.(*ast.ExternalDecl); ok && e.Access != nil {
			for _, id := range e.Access.Names {
				systems[id.Name] = true
			}
		}
	}
	for _, d := range decls {
		t, ok := d.(*ast.TestDecl)
		if !ok || t.Lesson == nil {
			continue
		}
		if t.Demo {
			c.bag.Add(diag.E0807, rangeOf(t.Lesson), textLessonDemo)
			continue
		}
		if prev := lessons[t.Lesson.Value]; prev != nil {
			c.bag.Add(diag.E0807, rangeOf(t.Lesson), fmt.Sprintf(textLessonTwice, t.Lesson.Value)).Note(rangeOf(prev), noteDeclared)
			continue
		}
		lessons[t.Lesson.Value] = t.Lesson
		var steps []ast.TestStep
		if t.When != nil {
			steps = t.When.Steps
		}
		// The languages the lesson is translated into: a step's ## line
		// "[de] …" (compiler plan 0057, T4); each when step a person takes
		// needs its text in every one of them.
		langs := map[string]bool{}
		all := steps
		if t.Given != nil {
			all = append(slices.Clone(t.Given.Steps), steps...)
		}
		for _, s := range all {
			if call, ok := s.(*ast.TestCall); ok && call.Doc != nil {
				for l := range hintLangs(call.Doc.Text()) {
					langs[l] = true
				}
			}
		}
		for _, s := range steps {
			call, ok := s.(*ast.TestCall)
			if !ok || call.As == nil || systems[call.As.Name] {
				continue
			}
			if call.Doc == nil {
				c.bag.Add(diag.W1601, rangeOf(call.Call), t.Lesson.Value)
				continue
			}
			has := hintLangs(call.Doc.Text())
			for _, l := range slices.Sorted(maps.Keys(langs)) {
				if !has[l] {
					c.bag.Add(diag.W1602, rangeOf(call.Call), t.Lesson.Value, l, l)
				}
			}
		}
	}
	for _, d := range decls {
		f := c.fileOf(d.Pos())
		co, ok := d.(*ast.CourseDecl)
		if !ok {
			if f != nil && f.course {
				c.bag.Add(diag.E0807, rangeOf(d), textCourseOnly)
			}
			continue
		}
		if f == nil || !f.course {
			c.bag.Add(diag.E0807, rangeOf(co.Name), textCourseFile)
		}
		if c.info.Roles[co.Role.Name] == nil && !c.isActor(co.Role) {
			c.bag.Add(diag.E0807, rangeOf(co.Role), fmt.Sprintf(textCourseRole, co.Role.Name))
		}
		for _, l := range co.Lessons {
			if lessons[l.Value] == nil {
				c.bag.Add(diag.E0807, rangeOf(l), fmt.Sprintf(textCourseLesson, l.Value, l.Value))
			}
		}
	}
}

// isActor reports whether a course names an actor (a dotted name of another
// context, or one of its own).
func (c *checker) isActor(id *ast.Ident) bool {
	d := c.lookup(id, strings.Split(id.Name, ".")...)
	return d != nil && d.Kind == types.ActorDecl
}

// hintLangs are the languages of a step's ## text's translations: its lines
// "[de] …".
func hintLangs(text string) map[string]bool {
	out := map[string]bool{}
	for _, l := range strings.Split(text, "\n") {
		if len(l) > 5 && l[0] == '[' && l[3] == ']' && l[4] == ' ' {
			out[l[1:3]] = true
		}
	}
	return out
}

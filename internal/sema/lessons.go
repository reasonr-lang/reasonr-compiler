package sema

import (
	"fmt"

	"github.com/tycheg/reasonr-compiler/internal/ast"
	"github.com/tycheg/reasonr-compiler/internal/diag"
)

var (
	textCourseFile   = "a course lies in a *.course.rr file"
	textCourseOnly   = "a *.course.rr file holds courses only: course \"Name\" (role) with its lessons' titles"
	textCourseRole   = "the course's role %s is not a role of the model"
	textCourseLesson = "no lesson %q: a lesson is a test marked @lesson(%q)"
	textLessonTwice  = "two lessons are titled %q"
	textLessonDemo   = "a demo scenario is not a lesson: mark a test @lesson"
)

// checkLessons checks the lessons and the courses (compiler plan 0045): a
// lesson's title is unique and each step a person takes has its ## text; a
// course stands in a *.course.rr file, which holds only courses, names a
// role of the model and lessons that exist.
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
		if t.Given != nil {
			steps = append(steps, t.Given.Steps...)
		}
		if t.When != nil {
			steps = append(steps, t.When.Steps...)
		}
		for _, s := range steps {
			call, ok := s.(*ast.TestCall)
			if !ok || call.As == nil || systems[call.As.Name] || call.Doc != nil {
				continue
			}
			c.bag.Add(diag.W1601, rangeOf(call.Call), t.Lesson.Value)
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
		if c.info.Roles[co.Role.Name] == nil {
			c.bag.Add(diag.E0807, rangeOf(co.Role), fmt.Sprintf(textCourseRole, co.Role.Name))
		}
		for _, l := range co.Lessons {
			if lessons[l.Value] == nil {
				c.bag.Add(diag.E0807, rangeOf(l), fmt.Sprintf(textCourseLesson, l.Value, l.Value))
			}
		}
	}
}

package siq

import (
	"fmt"
	"slices"
	"strings"
)

// Links into a global directory are resolved before applying inheritance.
// Keep individual credits short as each may be reused across many questions.
type credits struct {
	author, source string
	notes          []string
	showman        string
}

func (p *importer) resolveReferences(data *document) {
	p.authors = p.directory("Texts/authors.xml", data.Authors)
	p.sources = p.directory("Texts/sources.xml", data.Sources)
}

func (p *importer) directory(filename string, groups []reference) map[string]string {
	if f := p.files.lookup(filename); f != nil {
		var legacy reference
		if err := readXML(f, &legacy); err != nil {
			p.warn("Не удалось прочитать справочник %s.", filename)
		} else {
			groups = append(groups, legacy)
		}
	}
	entries := make(map[string]string)
	for _, group := range groups {
		rows := group.Authors
		if group.ID != "" {
			rows = []reference{group}
		} else if len(group.Sources) > 0 {
			rows = group.Sources
		}
		for _, row := range rows {
			var value string
			if row.Title != "" {
				var author string
				if len(row.Authors) > 0 {
					author = row.Authors[0].Text
				}
				value = strings.Join(nonempty([]string{author, row.Title, row.Publish, row.Year}), ", ")
			} else {
				value = strings.Join(nonempty([]string{row.Name, row.SecondName, row.Surname}), " ")
			}
			if row.ID != "" {
				entries[row.ID] = fmt.Sprintf("%.512s", first(value, row.Text))
			}
		}
	}
	return entries
}

func (p *importer) credits(i info, parent credits) credits {
	c := parent
	c.author = resolve(i.Authors, p.authors, parent.author)
	c.source = resolve(i.Sources, p.sources, parent.source)
	// Private notes follow the package hierarchy but never enter the
	// public comment. Reuse shared text when the child adds no new note.
	if note := strings.TrimSpace(i.ShowmanComments); note != "" && !slices.Contains(c.notes, note) {
		c.notes = append(c.notes, note)
		c.showman = strings.Join(c.notes, "\n")
	}
	return c
}

func resolve(values []string, entries map[string]string, fallback string) string {
	var parts []string
	size := 0
	for _, v := range values {
		text := strings.TrimSpace(v)
		if strings.HasPrefix(text, "@") {
			id, spec, _ := strings.Cut(text[1:], "#")
			text = entries[id]
			if text != "" && spec != "" {
				text += ", " + spec
			}
		}
		if text != "" {
			parts = append(parts, text)
			size += len(text)
			if size >= 1024 {
				break
			}
		}
	}
	if len(parts) == 0 {
		return fallback
	}
	return fmt.Sprintf("%.512s", strings.Join(parts, ", "))
}

func (c credits) comment(raw string) string {
	parts := nonempty([]string{raw})
	if c.author != "" {
		parts = append(parts, "Автор: "+c.author)
	}
	if c.source != "" {
		parts = append(parts, "Источник: "+c.source)
	}
	return strings.Join(parts, "\n")
}

package admin

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"html/template"
	"net/http"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static/*
var staticFS embed.FS

type pageData struct {
	Title string
	CSRF  string
	Email string
	Error string
}

type pageTemplates struct {
	pages map[string]*template.Template
}

func loadTemplates() (*pageTemplates, error) {
	names := []string{"login.html", "dashboard.html", "error.html", "clients.html", "client_detail.html", "leads.html", "lead_detail.html", "review.html", "sync.html"}
	pages := make(map[string]*template.Template, len(names))
	for _, name := range names {
		tmpl, err := template.New("layout").Funcs(templateFuncs()).ParseFS(
			templateFS,
			"templates/layout.html",
			"templates/"+name,
		)
		if err != nil {
			return nil, fmt.Errorf("parse template %s: %w", name, err)
		}
		pages[name] = tmpl
	}
	return &pageTemplates{pages: pages}, nil
}

func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"csrfField": csrfField,
	}
}

func csrfField(token string) template.HTML {
	return template.HTML(
		`<input type="hidden" name="csrf" value="` +
			template.HTMLEscapeString(token) +
			`">`,
	)
}

func (s *Server) render(
	ctx context.Context,
	w http.ResponseWriter,
	status int,
	page string,
	data any,
) {
	s.renderNamed(ctx, w, status, page, "layout", data)
}

func (s *Server) renderNamed(
	ctx context.Context,
	w http.ResponseWriter,
	status int,
	page string,
	name string,
	data any,
) {
	if err := ctx.Err(); err != nil {
		return
	}
	tmpl, ok := s.templates.pages[page]
	if !ok {
		s.renderError(ctx, w, pageData{Title: "Error"})
		return
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		s.renderError(ctx, w, pageData{Title: "Error"})
		return
	}
	s.writeHTML(w, status, buf.Bytes())
}

func (s *Server) writeHTML(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if _, err := w.Write(body); err != nil {
		return
	}
}

func (s *Server) renderError(ctx context.Context, w http.ResponseWriter, data pageData) {
	if err := ctx.Err(); err != nil {
		return
	}
	tmpl, ok := s.templates.pages["error.html"]
	if !ok {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "layout", data); err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusInternalServerError)
	if _, err := w.Write(buf.Bytes()); err != nil {
		return
	}
}

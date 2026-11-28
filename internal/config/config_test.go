package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTemplateAndSet(t *testing.T) {
	p := filepath.Join(t.TempDir(), "ember.toml")
	tpl := strings.NewReplacer("{{POWER}}", "observe", "{{PATCH}}", "balanced", "{{REMEDIATION}}", "balanced",
		"{{MAIL_ENABLED}}", "false", "{{MAIL_HOST}}", "", "{{MAIL_PORT}}", "587", "{{MAIL_SECURITY}}", "starttls",
		"{{MAIL_USER}}", "", "{{MAIL_FROM}}", "", "{{MAIL_TO}}", "").Replace(Template)
	os.WriteFile(p, []byte(tpl), 0o644)
	c, err := LoadFrom(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.Agent.Power != "observe" || c.LLM.FastModel != "deepseek-flash" {
		t.Fatalf("unexpected: %+v", c.Agent)
	}
	if err := SetValue(p, "agent", "power", `"admin"`); err != nil {
		t.Fatal(err)
	}
	if err := SetValue(p, "mail", "to", `["a@b.c", "d@e.f"]`); err != nil {
		t.Fatal(err)
	}
	if err := SetValue(p, "newsec", "k", `1`); err != nil {
		t.Fatal(err)
	}
	c, err = LoadFrom(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.Agent.Power != "admin" || len(c.Mail.To) != 2 {
		t.Fatalf("set failed: %v %v", c.Agent.Power, c.Mail.To)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "# POWER LEVEL") {
		t.Fatal("comments lost")
	}
	if !InWindow("23:00-01:00", 30) || InWindow("03:00-04:30", 300) {
		t.Fatal("window logic")
	}
}

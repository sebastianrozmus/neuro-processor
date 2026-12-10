package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFallsBackToDataDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	for _, key := range []string{"NEURO_LLM_MODEL", "NEURO_TALK_MODEL"} {
		t.Setenv(key, "")
		os.Unsetenv(key)
	}

	dir, err := os.UserConfigDir()
	if err != nil {
		t.Skip(err)
	}

	data := filepath.Join(dir, "neuro-processor")
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatal(err)
	}

	write := func(path, text string) {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(data, localEnvFile), "NEURO_LLM_MODEL=gemma3:4b\nNEURO_TALK_MODEL=neuro-npc\n")

	work := t.TempDir()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(work); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(previous) })

	if cfg := Load(); cfg.Model != "gemma3:4b" || cfg.TalkModel != "neuro-npc" {
		t.Errorf("data directory settings not read: model %q, talk %q", cfg.Model, cfg.TalkModel)
	}

	write(filepath.Join(work, localEnvFile), "NEURO_TALK_MODEL=local\n")
	if cfg := Load(); cfg.Model != "gemma3:4b" || cfg.TalkModel != "local" {
		t.Errorf("working directory should win: model %q, talk %q", cfg.Model, cfg.TalkModel)
	}
}

func TestFightsMayHaveAModelOfTheirOwn(t *testing.T) {
	t.Setenv("NEURO_TALK_MODEL", "neuro-npc-run17")
	t.Setenv("NEURO_GM_MODEL", "neuro-npc-run16dh")
	if cfg := Load(); cfg.TalkModel != "neuro-npc-run17" || cfg.MasterModel != "neuro-npc-run16dh" {
		t.Errorf("talk %q, master %q", cfg.TalkModel, cfg.MasterModel)
	}

	t.Setenv("NEURO_GM_MODEL", "")
	if cfg := Load(); cfg.MasterModel != "" {
		t.Errorf("an empty NEURO_GM_MODEL should leave the fights to the talking model, got %q", cfg.MasterModel)
	}
}

func TestSlotCasesAreOffUnlessAsked(t *testing.T) {
	t.Setenv("NEURO_SLOT_PRZYPADEK", "")
	if cfg := Load(); cfg.SlotCases {
		t.Error("an empty NEURO_SLOT_PRZYPADEK should leave the slots in the accusative")
	}

	t.Setenv("NEURO_SLOT_PRZYPADEK", "1")
	if cfg := Load(); !cfg.SlotCases {
		t.Error("NEURO_SLOT_PRZYPADEK=1 should switch the cases of slots on")
	}
}

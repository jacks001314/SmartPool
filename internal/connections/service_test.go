package connections

import (
	"reflect"
	"testing"
)

func TestNormalizeModelIDsStripsBifrostProviderPrefix(t *testing.T) {
	got := normalizeModelIDs("openai", []string{
		"openai/gpt-5.1",
		"gpt-5.1",
		"openai/anthropic/claude-3.5-sonnet",
		"openai/deepseek-chat",
	})
	want := []string{"anthropic/claude-3.5-sonnet", "deepseek-chat", "gpt-5.1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalizeModelIDs() = %#v, want %#v", got, want)
	}
}

func TestNormalizeModelIDsKeepsUnqualifiedSlashModelIDs(t *testing.T) {
	got := normalizeModelIDs("deepseek", []string{"meta-llama/llama-3.3-70b", "DeepSeek/deepseek-chat"})
	want := []string{"deepseek-chat", "meta-llama/llama-3.3-70b"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalizeModelIDs() = %#v, want %#v", got, want)
	}
}

func TestNormalizeModelIDsStripsOpenAIAdapterPrefixForCustomProvider(t *testing.T) {
	got := normalizeModelIDs("my-relay", []string{
		"openai/gpt-5.1",
		"openai/anthropic/claude-sonnet-4",
	})
	want := []string{"anthropic/claude-sonnet-4", "gpt-5.1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalizeModelIDs() = %#v, want %#v", got, want)
	}
}

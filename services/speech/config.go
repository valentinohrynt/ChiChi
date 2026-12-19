package speech

import (
	"strings"
	"time"

	"app/services/runtimeoptions"
)

// ConfiguredTTS builds the OpenAI-compatible speech synthesis provider from
// runtime configuration. It validates configuration only and performs no
// network calls.
func ConfiguredTTS() (*OpenAITTS, error) {
	cfg := OpenAIConfig{
		ID: "openai-tts", BaseURL: strings.TrimSpace(runtimeoptions.Get("CHICHI_TTS_BASE_URL")),
		APIKey: strings.TrimSpace(runtimeoptions.Get("CHICHI_TTS_API_KEY")),
		Model:  strings.TrimSpace(runtimeoptions.Get("CHICHI_TTS_MODEL")),
		Local:  runtimeoptions.Get("CHICHI_TTS_LOCAL") == "true", Timeout: 25 * time.Second,
	}
	if cfg.Model == "" {
		cfg.Model = "gpt-4o-mini-tts"
	}
	return NewOpenAITTS(cfg)
}

// ConfiguredSTT builds the OpenAI-compatible transcription provider from
// runtime configuration, preserving the legacy transcription key fallbacks.
func ConfiguredSTT() (*OpenAICompatibleSTT, error) {
	key := strings.TrimSpace(runtimeoptions.Get("CHICHI_STT_API_KEY"))
	if key == "" {
		key = strings.TrimSpace(runtimeoptions.Get("CHICHI_TRANSCRIPTION_API_KEY"))
	}
	model := strings.TrimSpace(runtimeoptions.Get("CHICHI_STT_MODEL"))
	if model == "" {
		model = strings.TrimSpace(runtimeoptions.Get("CHICHI_TRANSCRIPTION_MODEL"))
	}
	if model == "" {
		model = "gpt-4o-mini-transcribe"
	}
	cfg := OpenAIConfig{
		ID: "openai-stt", BaseURL: strings.TrimSpace(runtimeoptions.Get("CHICHI_STT_BASE_URL")),
		APIKey: key, Model: model, Local: runtimeoptions.Get("CHICHI_STT_LOCAL") == "true", Timeout: 25 * time.Second,
	}
	return NewOpenAICompatibleSTT(cfg)
}

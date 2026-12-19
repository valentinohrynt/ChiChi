package admin

import (
	"encoding/base64"
	"io"
	"net/http"
	"strings"

	"app/services"
	"app/services/operators"
	"app/services/runtimeoptions"
	"app/services/speech"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func ttsProvider() (*speech.OpenAITTS, error) {
	return speech.ConfiguredTTS()
}

func sttProvider() (*speech.OpenAICompatibleSTT, error) {
	return speech.ConfiguredSTT()
}

func AudioIndex(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	enabled := services.From(r).Features.TTSEnabled
	ttsReady, sttReady := false, false
	ttsError, sttError := "", ""
	if enabled {
		if _, err := ttsProvider(); err == nil {
			ttsReady = true
		} else {
			ttsError = err.Error()
		}
		if _, err := sttProvider(); err == nil {
			sttReady = true
		} else {
			sttError = err.Error()
		}
	}
	voice := runtimeoptions.Get("CHICHI_TTS_VOICE")
	if voice == "" {
		voice = "alloy"
	}
	format := runtimeoptions.Get("CHICHI_TTS_FORMAT")
	if format == "" {
		format = "mp3"
	}
	model := runtimeoptions.Get("CHICHI_TTS_MODEL")
	if model == "" {
		model = "gpt-4o-mini-tts"
	}
	return inertia.Render("Audio", inertia.Props{
		"role": "admin", "enabled": enabled, "tts_ready": ttsReady, "stt_ready": sttReady,
		"tts_error": ttsError, "stt_error": sttError, "default_voice": voice,
		"default_format": format, "default_model": model,
	})
}

func AudioSynthesize(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if !services.From(r).Features.TTSEnabled {
		return web.JSON(map[string]string{"error": "TTS is disabled."}).WithStatus(404)
	}
	var f struct {
		Text     string  `json:"text"`
		Voice    string  `json:"voice"`
		Format   string  `json:"format"`
		Model    string  `json:"model"`
		Language string  `json:"language"`
		Speed    float64 `json:"speed"`
	}
	if r.BindInto(&f) != nil {
		return web.JSON(map[string]string{"error": "Invalid TTS request."}).WithStatus(422)
	}
	provider, err := ttsProvider()
	if err != nil {
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(503)
	}
	if strings.TrimSpace(f.Voice) == "" {
		f.Voice = runtimeoptions.Get("CHICHI_TTS_VOICE")
		if f.Voice == "" {
			f.Voice = "alloy"
		}
	}
	if strings.TrimSpace(f.Format) == "" {
		f.Format = runtimeoptions.Get("CHICHI_TTS_FORMAT")
		if f.Format == "" {
			f.Format = "mp3"
		}
	}
	output, err := provider.Synthesize(r, speech.TTSRequest{
		Text: f.Text, Voice: f.Voice, Format: f.Format, Model: strings.TrimSpace(f.Model),
		Language: strings.TrimSpace(f.Language), Speed: f.Speed,
	})
	if err != nil {
		status := 422
		if strings.Contains(strings.ToLower(err.Error()), "unavailable") {
			status = 503
		}
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(status)
	}
	response := map[string]any{
		"audio_base64": base64.StdEncoding.EncodeToString(output.Bytes),
		"mime":         output.MIME, "format": output.Format, "provider": output.Provider, "bytes": len(output.Bytes),
	}
	if err := recordAudit(r, "audio.tts", "speech", output.Provider, "success", map[string]any{"format": output.Format, "model": f.Model, "characters": len([]rune(f.Text))}); err != nil {
		response["warning"] = "Speech generated but audit logging failed."
	}
	return web.JSON(response)
}

func AudioTranscribe(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if !services.From(r).Features.TTSEnabled {
		return web.JSON(map[string]string{"error": "Speech processing is disabled."}).WithStatus(404)
	}
	var form struct {
		File *web.Upload `json:"file"`
	}
	if err := r.BindInto(&form); err != nil || form.File == nil {
		return web.JSON(map[string]string{"error": "Audio file required."}).WithStatus(422)
	}
	if form.File.Size > 10*1024*1024 {
		return web.JSON(map[string]string{"error": "Audio file must be 10 MiB or smaller."}).WithStatus(413)
	}
	file, err := form.File.Open()
	if err != nil {
		return web.JSON(map[string]string{"error": "Audio file unavailable."}).WithStatus(422)
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 10*1024*1024+1))
	if err != nil || len(raw) > 10*1024*1024 {
		return web.JSON(map[string]string{"error": "Audio file must be 10 MiB or smaller."}).WithStatus(413)
	}
	mime := form.File.ContentType()
	if mime == "" || mime == "application/octet-stream" {
		mime = http.DetectContentType(raw)
	}
	provider, err := sttProvider()
	if err != nil {
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(503)
	}
	transcript, err := provider.Transcribe(r, speech.AudioInput{
		Bytes: raw, MIME: mime, Filename: form.File.Name,
	}, speech.STTOptions{})
	if err != nil {
		status := 422
		if strings.Contains(strings.ToLower(err.Error()), "unavailable") || strings.Contains(strings.ToLower(err.Error()), "failed") {
			status = 503
		}
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(status)
	}
	response := map[string]any{
		"text": transcript.Text, "language": transcript.Language, "duration_ms": transcript.DurationMS, "provider": transcript.Provider,
	}
	if err := recordAudit(r, "audio.stt", "speech", transcript.Provider, "success", map[string]any{"language": transcript.Language, "duration_ms": transcript.DurationMS}); err != nil {
		response["warning"] = "Transcript generated but audit logging failed."
	}
	return web.JSON(response)
}

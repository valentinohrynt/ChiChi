package speech

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOpenAICompatibleSTT(t *testing.T) {
	called := false
	provider, err := NewOpenAICompatibleSTT(OpenAIConfig{
		ID: "local-whisper", BaseURL: "http://127.0.0.1:9000/v1", Model: "whisper-1", Local: true, Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			called = true
			if r.URL.String() != "http://127.0.0.1:9000/v1/audio/transcriptions" || r.Header.Get("Authorization") != "" {
				t.Fatalf("unexpected STT request %s", r.URL)
			}
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
				t.Fatal("multipart content type missing")
			}
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"text":" halo dunia ","language":"id","duration":1.5}`))}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	transcript, err := provider.Transcribe(context.Background(), AudioInput{Bytes: []byte("fake-audio"), MIME: "audio/ogg"}, STTOptions{Language: "id"})
	if err != nil || !called || transcript.Text != "halo dunia" || transcript.Language != "id" || transcript.DurationMS != 1500 || transcript.Provider != "local-whisper" {
		t.Fatalf("transcript: %#v %v", transcript, err)
	}
	if provider.Capabilities().Local != true {
		t.Fatal("local capability missing")
	}
	if _, err := provider.Transcribe(context.Background(), AudioInput{Bytes: []byte("x"), MIME: "text/plain"}, STTOptions{}); err == nil {
		t.Fatal("invalid audio MIME accepted")
	}
	if _, err := provider.Transcribe(context.Background(), AudioInput{Bytes: []byte("x"), MIME: "audio/ogg"}, STTOptions{Language: "bad language"}); err == nil {
		t.Fatal("invalid language accepted")
	}
}

func TestOpenAITTS(t *testing.T) {
	var payload map[string]any
	provider, err := NewOpenAITTS(OpenAIConfig{
		ID: "tts", APIKey: "secret", Model: "gpt-4o-mini-tts", Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != "https://api.openai.com/v1/audio/speech" || r.Header.Get("Authorization") != "Bearer secret" {
				t.Fatalf("unexpected TTS request %s", r.URL)
			}
			body, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(body, &payload)
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader([]byte("mp3-bytes")))}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	output, err := provider.Synthesize(context.Background(), TTSRequest{Text: "Halo", Voice: "alloy", Format: "mp3", Speed: 1.25, Language: "id"})
	if err != nil || string(output.Bytes) != "mp3-bytes" || output.MIME != "audio/mpeg" || payload["voice"] != "alloy" || payload["input"] != "Halo" || payload["speed"] != 1.25 {
		t.Fatalf("tts output: %#v payload=%#v err=%v", output, payload, err)
	}
	for _, bad := range []TTSRequest{{Text: "", Voice: "alloy"}, {Text: "x", Voice: "bad voice"}, {Text: "x", Voice: "alloy", Format: "exe"}, {Text: "x", Voice: "alloy", Speed: 9}} {
		if _, err := provider.Synthesize(context.Background(), bad); err == nil {
			t.Fatalf("invalid TTS request accepted: %#v", bad)
		}
	}
	if _, err := NewOpenAITTS(OpenAIConfig{ID: "x", Model: "m"}); err == nil {
		t.Fatal("cloud TTS without key accepted")
	}
	registry := NewRegistry()
	if err := registry.RegisterSTT(&fakeSTT{}); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.STT("fake"); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.TTS("missing"); err == nil {
		t.Fatal("missing TTS provider resolved")
	}
}

type fakeSTT struct{}

func (fakeSTT) ID() string                    { return "fake" }
func (fakeSTT) Capabilities() STTCapabilities { return STTCapabilities{Local: true} }
func (fakeSTT) Transcribe(context.Context, AudioInput, STTOptions) (Transcript, error) {
	return Transcript{Text: "ok", Provider: "fake"}, nil
}

func TestOpenAITTSEnforcesTimeoutAndOutputLimit(t *testing.T) {
	blocking, err := NewOpenAITTS(OpenAIConfig{
		ID: "tts", BaseURL: "http://127.0.0.1:9000/v1", Model: "model", Local: true, Timeout: 5 * time.Second,
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			<-r.Context().Done()
			return nil, r.Context().Err()
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()
	started := time.Now()
	if _, err := blocking.Synthesize(ctx, TTSRequest{Text: "hello", Voice: "alloy", Format: "mp3"}); err == nil {
		t.Fatal("TTS timeout not reported")
	}
	if time.Since(started) > 2*time.Second {
		t.Fatalf("TTS did not honor parent context deadline: %s", time.Since(started))
	}
	oversized, err := NewOpenAITTS(OpenAIConfig{
		ID: "tts", BaseURL: "http://127.0.0.1:9000/v1", Model: "model", Local: true, MaxBytes: 1024, Timeout: time.Second,
		Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(bytes.Repeat([]byte{'a'}, 1025))), Header: make(http.Header)}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := oversized.Synthesize(context.Background(), TTSRequest{Text: "hello", Voice: "alloy", Format: "mp3"}); err == nil {
		t.Fatal("oversized TTS output accepted")
	}
}

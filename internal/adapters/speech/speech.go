// Package speech turns sound into words and words into sound, with models that run on this computer.
package speech

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	sherpa "github.com/k2-fsa/sherpa-onnx-go/sherpa_onnx"

	"github.com/deep-muni/voice-assistant/internal/core/voice"
)

const (
	// HearingRate is the sound that Ears need: this many samples a second, one channel.
	HearingRate = 16000

	threads = 4

	// "Jarvis" without its start sounds like "Yeah", so reading begins a little before speech was noticed.
	lead        = HearingRate * 6 / 10
	keptSamples = HearingRate * 35

	hearingModel  = "sherpa-onnx-nemo-parakeet-tdt-0.6b-v2-int8"
	detectorModel = "silero_vad.onnx"
	voiceModel    = "vits-piper-en_GB-alan-medium"

	levelWithOnlineVoice = 0.6
)

// Ears find speech in a stream of sound and read each sentence when it ends.
type Ears struct {
	detector *sherpa.VoiceActivityDetector
	reader   *sherpa.OfflineRecognizer
	recent   voice.Recent
}

func NewEars(models string) (*Ears, error) {
	folder := filepath.Join(models, hearingModel)
	var reading sherpa.OfflineRecognizerConfig
	reading.FeatConfig = sherpa.FeatureConfig{SampleRate: HearingRate, FeatureDim: 80}
	reading.DecodingMethod = "greedy_search"
	reading.ModelConfig = sherpa.OfflineModelConfig{
		Transducer: sherpa.OfflineTransducerModelConfig{
			Encoder: filepath.Join(folder, "encoder.int8.onnx"),
			Decoder: filepath.Join(folder, "decoder.int8.onnx"),
			Joiner:  filepath.Join(folder, "joiner.int8.onnx"),
		},
		Tokens: filepath.Join(folder, "tokens.txt"), ModelType: "nemo_transducer", NumThreads: threads, Provider: "cpu",
	}
	detecting := sherpa.VadModelConfig{
		SileroVad: sherpa.SileroVadModelConfig{
			Model: filepath.Join(models, detectorModel), Threshold: 0.5, WindowSize: 512,
			MinSilenceDuration: 0.8, MinSpeechDuration: 0.25, MaxSpeechDuration: 30,
		},
		SampleRate: HearingRate, NumThreads: 1, Provider: "cpu",
	}
	transducer := reading.ModelConfig.Transducer
	if err := mustExist(transducer.Encoder, transducer.Decoder, transducer.Joiner, reading.ModelConfig.Tokens, detecting.SileroVad.Model); err != nil {
		return nil, err
	}
	reader, detector := sherpa.NewOfflineRecognizer(&reading), sherpa.NewVoiceActivityDetector(&detecting, 60)
	if reader == nil || detector == nil {
		return nil, errors.New("the hearing models could not be loaded")
	}
	return &Ears{detector: detector, reader: reader, recent: voice.Recent{Keeps: keptSamples}}, nil
}

func (e *Ears) Hear(sound []float32) (string, bool) {
	e.recent.Add(sound)
	e.detector.AcceptWaveform(sound)
	if e.detector.IsEmpty() {
		return "", false
	}
	speech := e.detector.Front()
	e.detector.Pop()
	return e.Read(e.recent.Between(speech.Start-lead, speech.Start+len(speech.Samples))), true
}

// Read turns one piece of speech into words.
func (e *Ears) Read(sound []float32) string {
	stream := sherpa.NewOfflineStream(e.reader)
	defer sherpa.DeleteOfflineStream(stream)
	stream.AcceptWaveform(HearingRate, sound)
	e.reader.Decode(stream)
	return stream.GetResult().Text
}

// Speaking reports whether someone is in the middle of a sentence.
func (e *Ears) Speaking() bool { return e.detector.IsSpeech() }

func (e *Ears) Forget() {
	e.detector.Reset()
	e.recent.Forget()
}

func (e *Ears) Close() {
	sherpa.DeleteVoiceActivityDetector(e.detector)
	sherpa.DeleteOfflineRecognizer(e.reader)
}

// Voice reads text aloud with a model on this computer.
type Voice struct{ model *sherpa.OfflineTts }

func NewVoice(models string) (*Voice, error) {
	folder := filepath.Join(models, voiceModel)
	settings := sherpa.OfflineTtsConfig{MaxNumSentences: 1}
	settings.Model.NumThreads, settings.Model.Provider = threads, "cpu"
	settings.Model.Vits = sherpa.OfflineTtsVitsModelConfig{
		Model: filepath.Join(folder, "en_GB-alan-medium.onnx"), Tokens: filepath.Join(folder, "tokens.txt"),
		DataDir: filepath.Join(folder, "espeak-ng-data"), NoiseScale: 0.667, NoiseScaleW: 0.8, LengthScale: 1,
	}
	if err := mustExist(settings.Model.Vits.Model, settings.Model.Vits.Tokens, settings.Model.Vits.DataDir); err != nil {
		return nil, err
	}
	model := sherpa.NewOfflineTts(&settings)
	if model == nil {
		return nil, errors.New("the voice could not be loaded")
	}
	return &Voice{model: model}, nil
}

func (v *Voice) Speak(_ context.Context, text string) (voice.Speech, error) {
	spoken := v.model.Generate(text, 0, 1)
	for i := range spoken.Samples {
		spoken.Samples[i] *= levelWithOnlineVoice
	}
	return voice.Speech{Sound: spoken.Samples, Rate: spoken.SampleRate}, nil
}

func (v *Voice) Close() { sherpa.DeleteOfflineTts(v.model) }

// mustExist is checked first, because the library ends the whole program when a file is missing.
func mustExist(paths ...string) error {
	for _, path := range paths {
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("a speech model is missing (bin/setup downloads them): %w", err)
		}
	}
	return nil
}

package speech

import (
	"os"
	"strings"
	"testing"
)

const installed = "../../../models"

func TestJarvisHearsASentenceAsItWasSpoken(t *testing.T) {
	if _, err := os.Stat(installed); err != nil {
		t.Skip("the speech models are not installed")
	}
	voice, err := NewVoice(installed)
	if err != nil {
		t.Fatal(err)
	}
	defer voice.Close()
	ears, err := NewEars(installed)
	if err != nil {
		t.Fatal(err)
	}
	defer ears.Close()

	for _, words := range []string{"open visual studio code", "turn the volume down please"} {
		spoken, err := voice.Speak(t.Context(), "Jarvis, "+words+".")
		if err != nil {
			t.Fatal(err)
		}
		heard := listen(ears, forEars(spoken.Sound, spoken.Rate))
		if !strings.HasSuffix(strings.ToLower(strings.Trim(heard, ".")), words) {
			t.Errorf("%q was heard as %q", words, heard)
		}
	}
	if heard := listen(ears, make([]float32, 3*HearingRate)); heard != "" {
		t.Errorf("silence was heard as %q", heard)
	}
}

func TestMissingModelsAreReported(t *testing.T) {
	if _, err := NewEars(t.TempDir()); err == nil {
		t.Error("missing hearing models went unnoticed")
	}
	if _, err := NewVoice(t.TempDir()); err == nil {
		t.Error("a missing voice went unnoticed")
	}
}

// listen plays the sound to the ears in tenths of a second, between moments of silence.
func listen(ears *Ears, sound []float32) string {
	silence := make([]float32, HearingRate*3/2)
	all := append(append(append([]float32{}, silence...), sound...), silence...)
	var heard []string
	for start := 0; start < len(all); start += HearingRate / 10 {
		if sentence, finished := ears.Hear(all[start:min(start+HearingRate/10, len(all))]); finished {
			heard = append(heard, sentence)
		}
	}
	return strings.Join(heard, " ")
}

func forEars(sound []float32, rate int) []float32 {
	converted := make([]float32, len(sound)*HearingRate/rate)
	for i := range converted {
		converted[i] = sound[i*rate/HearingRate]
	}
	return converted
}

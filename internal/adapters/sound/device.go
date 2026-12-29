// Package sound records from the microphone and plays through the speakers, the same way on every system.
package sound

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/gen2brain/malgo"
)

const (
	bytesPerSample = 4
	chunkLength    = 100 // milliseconds
	// A busy computer hands over the next piece late, which crackles unless enough sound waits meanwhile.
	pieceLength, waitingPieces = 300, 2 // milliseconds, pieces
	// The last samples are still on their way to the speakers when the final piece has been handed over.
	fadeOut = pieceLength*waitingPieces*time.Millisecond + 200*time.Millisecond
)

// Devices are the microphone and the speakers chosen in the settings of the system.
type Devices struct {
	// systems are the sound systems to try. None means those that this computer has.
	systems []malgo.Backend
}

// Record gives one channel with this many samples a second, until it is stopped.
func (d Devices) Record(rate int, deliver func([]float32)) (func(), error) {
	settings := malgo.DefaultDeviceConfig(malgo.Capture)
	settings.Capture.Format, settings.Capture.Channels = malgo.FormatF32, 1
	settings.SampleRate, settings.PeriodSizeInMilliseconds = uint32(rate), chunkLength
	return d.start(settings, func(_, input []byte, _ uint32) { deliver(samples(input)) })
}

// Play returns when the sound has been heard, or at once when ctx ends.
func (d Devices) Play(ctx context.Context, sound []float32, rate int) error {
	settings := malgo.DefaultDeviceConfig(malgo.Playback)
	settings.Playback.Format, settings.Playback.Channels = malgo.FormatF32, 1
	settings.SampleRate, settings.PeriodSizeInMilliseconds, settings.Periods = uint32(rate), pieceLength, waitingPieces
	played, finish := make(chan struct{}), sync.Once{}
	stop, err := d.start(settings, func(output, _ []byte, _ uint32) {
		count := min(len(sound), len(output)/bytesPerSample)
		for i, sample := range sound[:count] {
			binary.LittleEndian.PutUint32(output[i*bytesPerSample:], math.Float32bits(sample))
		}
		if sound = sound[count:]; len(sound) == 0 {
			finish.Do(func() { close(played) })
		}
	})
	if err != nil {
		return err
	}
	defer stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-played:
	}
	select {
	case <-ctx.Done():
	case <-time.After(fadeOut):
	}
	return nil
}

func (d Devices) start(settings malgo.DeviceConfig, exchange malgo.DataProc) (stop func(), err error) {
	system, err := malgo.InitContext(d.systems, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, fmt.Errorf("reach the sound system: %w", err)
	}
	release := func() {
		// Nothing can be done when the sound system is already gone.
		_ = system.Uninit()
		system.Free()
	}
	device, err := malgo.InitDevice(system.Context, settings, malgo.DeviceCallbacks{Data: exchange})
	if err != nil {
		release()
		return nil, fmt.Errorf("open the sound device: %w", err)
	}
	stop = func() {
		device.Uninit()
		release()
	}
	if err := device.Start(); err != nil {
		stop()
		return nil, fmt.Errorf("start the sound device: %w", err)
	}
	return stop, nil
}

func samples(raw []byte) []float32 {
	converted := make([]float32, len(raw)/bytesPerSample)
	for i := range converted {
		converted[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*bytesPerSample:]))
	}
	return converted
}

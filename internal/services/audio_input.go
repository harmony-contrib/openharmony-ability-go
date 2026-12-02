package services

// AudioInputStream captures interleaved 16-bit signed little-endian PCM.
// Read blocks until audio data arrives or the stream ends, returning io.EOF
// after Stop or Close. Stop may be called from any goroutine to unblock Read;
// Close is idempotent and releases the native capturer.
type AudioInputStream interface {
	Read(pcm []byte) (int, error)
	Stop()
	Close() error
}

// AudioInput opens a native microphone capture stream.
type AudioInput interface {
	OpenAudioInput(sampleRate, channels int) (AudioInputStream, error)
}

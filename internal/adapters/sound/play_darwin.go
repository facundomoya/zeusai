package sound

func play(wav []byte) {
	if path := file(wav); path != "" {
		start("afplay", path)
	}
}

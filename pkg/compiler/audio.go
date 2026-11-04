package compiler

import (
	"fmt"
	"uvm/pkg/config"
)

func compileAudio(cfg *config.VMConfig) ([]string, error) {
	if cfg.Peripherals.Audio == "none" || cfg.Peripherals.Audio == "" {
		return nil, nil
	}

	freqOpt := ",out.frequency=48000"
	if cfg.Peripherals.EnableMic {
		freqOpt += ",in.frequency=48000"
	}
	micOpt := ""
	if !cfg.Peripherals.EnableMic {
		micOpt = ",in.voices=0"
	}
	sndOpt := fmt.Sprintf("sdl,id=snd0%s%s", freqOpt, micOpt)

	switch cfg.Peripherals.Audio {
	case "virtio":
		return []string{
			"-audiodev", sndOpt,
			"-device", "virtio-sound-pci,audiodev=snd0",
		}, nil

	case "intel-hda":
		codec := "hda-output,audiodev=snd0"
		if cfg.Peripherals.EnableMic {
			codec = "hda-duplex,audiodev=snd0"
		}
		return []string{
			"-audiodev", sndOpt,
			"-device", "intel-hda",
			"-device", codec,
		}, nil

	case "ac97":
		return []string{
			"-audiodev", sndOpt,
			"-device", "AC97,audiodev=snd0",
		}, nil

	default:
		return nil, fmt.Errorf("unrecognized audio mode: %s", cfg.Peripherals.Audio)
	}
}

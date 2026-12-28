// Command fixture generates a small, self-contained SIQ 5 pack for E2E tests.
// Run from the repository root with: go run ./tests/fixture /tmp/media.siq
package main

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/binary"
	"flag"
	"image"
	"image/color"
	"image/png"
	"io"
	"log"
	"math/rand/v2"
	"net/url"
	"os"
)

//go:embed content.xml
var content []byte

//go:embed touch.xml
var touchContent []byte

const sequence = `<!doctype html>
<html lang="ru">
<meta charset="utf-8">
<style>
body { margin: 0; display: grid; min-height: 100vh; place-items: center;
       background: #102139; color: #fff; font: bold 10vw system-ui; }
b { color: #fdc443; }
</style>
<body><div>2 &nbsp; 4 &nbsp; <b>?</b> &nbsp; 16</div></body>
</html>`

func main() {
	log.SetFlags(0)
	touch := flag.Bool("touch", false, "Вопросы для проверки сенсорной кнопки")
	flag.Parse()
	if flag.NArg() != 1 {
		log.Fatal("Использование: go run ./tests/fixture [-touch] <путь.siq>")
	}
	if *touch {
		content = touchContent
	}
	var buf bytes.Buffer
	if err := writeFixture(&buf); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(flag.Arg(0), buf.Bytes(), 0644); err != nil {
		log.Fatal(err)
	}
}

func writeFixture(out io.Writer) error {
	z := zip.NewWriter(out)
	for _, entry := range []struct {
		name string
		data []byte
	}{
		{"content.xml", content},
		{"Audio/click.wav", clicks()},
		{"Html/sequence.html", []byte(sequence)},
	} {
		w, err := z.Create(entry.name)
		if err != nil {
			return err
		}
		if _, err := w.Write(entry.data); err != nil {
			return err
		}
	}
	for i, name := range []string{"Фигуры 1.png", "circles.png"} {
		w, err := z.Create("Images/" + url.PathEscape(name))
		if err != nil {
			return err
		}
		if err := png.Encode(w, shapes(i == 1)); err != nil {
			return err
		}
	}
	return z.Close()
}

func shapes(answer bool) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 1000, 260))
	circle := color.RGBA{32, 172, 212, 255}
	square := color.RGBA{250, 169, 38, 255}
	for i := range 5 {
		x0 := 100 + i*200
		for x := -74; x <= 74; x++ {
			for y := -74; y <= 74; y++ {
				if i%2 == 0 && x*x+y*y <= 74*74 {
					img.SetRGBA(x0+x, 130+y, circle)
				} else if i%2 == 1 && !answer {
					img.SetRGBA(x0+x, 130+y, square)
				}
			}
		}
	}
	return img
}

// Two short, deterministic bursts of noise in a mono, 16-bit PCM WAV.
func clicks() []byte {
	const rate = 22050
	const samples = rate * 3 / 2
	data := make([]byte, 44+samples*2)
	put := binary.LittleEndian.PutUint32
	copy(data, "RIFF")
	put(data[4:], uint32(len(data)-8))
	copy(data[8:], "WAVEfmt ")
	put(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1) // PCM
	binary.LittleEndian.PutUint16(data[22:], 1) // mono
	put(data[24:], rate)
	put(data[28:], rate*2)
	binary.LittleEndian.PutUint16(data[32:], 2)
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	put(data[40:], samples*2)
	rng := rand.New(rand.NewPCG(11, 42))
	for _, start := range []int{rate / 4, rate} {
		const length = rate / 16
		for i := range length {
			value := (rng.IntN(24001) - 12000) * (length - i) / length
			binary.LittleEndian.PutUint16(data[44+2*(start+i):], uint16(value))
		}
	}
	return data
}

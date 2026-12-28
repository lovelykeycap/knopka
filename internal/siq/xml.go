package siq

import (
	"archive/zip"
	"bufio"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/encoding/unicode"
)

// XML names are namespace-independent. Some editors mix scenario/atom and
// params/item questions in the same file, so keep both until normalization.
type document struct {
	XMLName     xml.Name    `xml:"package"`
	Name        string      `xml:"name,attr"`
	Version     string      `xml:"version,attr"`
	Logo        string      `xml:"logo,attr"`
	Date        string      `xml:"date,attr"`
	Restriction string      `xml:"restriction,attr"`
	Difficulty  string      `xml:"difficulty,attr"`
	Language    string      `xml:"language,attr"`
	Tags        []string    `xml:"tags>tag"`
	Info        info        `xml:"info"`
	Authors     []reference `xml:"global>Authors"`
	Sources     []reference `xml:"global>Sources"`
	Rounds      []round     `xml:"rounds>round"`
}

type round struct {
	Name   string  `xml:"name,attr"`
	Type   string  `xml:"type,attr"`
	Info   info    `xml:"info"`
	Themes []theme `xml:"themes>theme"`
}

type theme struct {
	Name      string     `xml:"name,attr"`
	Info      info       `xml:"info"`
	Questions []question `xml:"questions>question"`
}

type question struct {
	Price  string `xml:"price,attr"`
	Type   string `xml:"type,attr"`
	Info   info   `xml:"info"`
	Legacy struct {
		Name   string  `xml:"name,attr"`
		Params []param `xml:"param"`
	} `xml:"type"`
	Scenario []item    `xml:"scenario>atom"`
	Script   *struct{} `xml:"script"`
	Params   []param   `xml:"params>param"`
	Right    []string  `xml:"right>answer"`
	Wrong    []string  `xml:"wrong>answer"`
}

type param struct {
	Name   string     `xml:"name,attr"`
	Value  string     `xml:",chardata"`
	Items  []item     `xml:"item"`
	Params []param    `xml:"param"`
	Range  *numberSet `xml:"numberSet"`
}

type numberSet struct {
	Minimum string `xml:"minimum,attr"`
	Maximum string `xml:"maximum,attr"`
	Step    string `xml:"step,attr"`
}

type item struct {
	Type      string `xml:"type,attr"`
	Value     string `xml:",chardata"`
	Ref       string `xml:"isRef,attr"`
	Placement string `xml:"placement,attr"`
	Wait      string `xml:"waitForFinish,attr"`
	Time      string `xml:"time,attr"`
	Duration  string `xml:"duration,attr"`
}

type info struct {
	Authors         []string `xml:"authors>author"`
	Sources         []string `xml:"sources>source"`
	Comments        string   `xml:"comments"`
	ShowmanComments string   `xml:"showmanComments"`
}

// A list may either contain Author/Source children (legacy Texts/*.xml and
// many v5 packages) or hold one reference directly under Authors/Sources.
type reference struct {
	ID         string      `xml:"id,attr"`
	Text       string      `xml:",chardata"`
	Name       string      `xml:"Name"`
	SecondName string      `xml:"SecondName"`
	Surname    string      `xml:"Surname"`
	Authors    []reference `xml:"Author"`
	Sources    []reference `xml:"Source"`
	Title      string      `xml:"Title"`
	Publish    string      `xml:"Publish"`
	Year       string      `xml:"Year"`
}

func readXML(f *zip.File, target any) error {
	if f.UncompressedSize64 > maxXMLSize {
		return errors.New("XML больше 16 МиБ")
	}
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	reader := bufio.NewReader(io.LimitReader(r, maxXMLSize+1))
	header, _ := reader.Peek(2)
	var src io.Reader = reader
	switch string(header) {
	case "\xff\xfe", "<\x00":
		src = unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder().Reader(reader)
	case "\xfe\xff", "\x00<":
		src = unicode.UTF16(unicode.BigEndian, unicode.UseBOM).NewDecoder().Reader(reader)
	}
	d := xml.NewDecoder(src)
	d.CharsetReader = func(label string, input io.Reader) (io.Reader, error) {
		if strings.HasPrefix(strings.ToLower(label), "utf-16") {
			return input, nil // already transcoded above
		}
		encoding, err := htmlindex.Get(label)
		if err != nil {
			return nil, fmt.Errorf("неизвестная кодировка %q", label)
		}
		return encoding.NewDecoder().Reader(input), nil
	}
	decoder := xml.NewTokenDecoder(&boundedXML{source: d})
	if err := decoder.Decode(target); err != nil {
		return err
	}
	// Drain the ZIP reader to validate its checksum and reject a second root.
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if _, ok := token.(xml.StartElement); ok {
			return errors.New("несколько корневых элементов XML")
		}
	}
}

// Bound nested parameters and repeated empty tags separately from byte size.
type boundedXML struct {
	source          *xml.Decoder
	depth, elements int
}

func (b *boundedXML) Token() (xml.Token, error) {
	token, err := b.source.Token()
	switch token.(type) {
	case xml.StartElement:
		b.depth++
		b.elements++
		if b.depth > 48 || b.elements > 200000 {
			return nil, errors.New("слишком сложная структура XML")
		}
	case xml.EndElement:
		b.depth--
	}
	return token, err
}

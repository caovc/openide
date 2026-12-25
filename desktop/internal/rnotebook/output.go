package rnotebook

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"strings"
)

// Output exposes only passive representations. HTML, SVG, Javascript,
// widget state, terminal links and file references are never activated.
// Rich alternatives remain in the original JSON until this cell is rerun.
type Output struct {
	Text        string
	PNG         string
	Error       bool
	Unsupported bool
}

const (
	MaxImageBytes = 8 << 20
	MaxPixels     = 8 << 20
	MaxText       = 1 << 20
)

// Image decodes the selected output on a worker, never while laying out cells.
func (o Output) Image() (image.Image, error) {
	if o.PNG == "" || len(o.PNG) > base64.StdEncoding.EncodedLen(MaxImageBytes)+(256<<10) {
		return nil, ErrLimit
	}
	data, err := base64.StdEncoding.DecodeString(o.PNG)
	if err != nil {
		return nil, ErrFormat
	}
	return decodePNG(data)
}

func decodePNG(data []byte) (image.Image, error) {
	if len(data) > MaxImageBytes {
		return nil, ErrLimit
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 {
		return nil, ErrFormat
	}
	if config.Width > MaxPixels/config.Height {
		return nil, ErrLimit
	}
	picture, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrFormat
	}
	return picture, nil
}

func readOutputs(src string) ([]Output, error) {
	var items []Output
	err := array(src, MaxOutputs, func(at span) error {
		obj := at.value(src)
		var kind, text, data, name, message, trace string
		err := fields(obj, func(key string, value span) error {
			raw := value.value(obj)
			var err error
			switch key {
			case "output_type":
				kind, err = stringValue(raw)
			case "ename":
				name, err = stringValue(raw)
			case "evalue":
				message, err = stringValue(raw)
			case "text":
				text = raw
			case "data":
				data = raw
			case "traceback":
				trace = raw
			}
			return err
		})
		if err != nil {
			return err
		}
		var item Output
		switch kind {
		case "stream":
			item.Text, err = multiline(text, MaxText)
		case "error":
			item.Error = true
			if trace != "" {
				item.Text, err = joinedLines(trace, "\n", MaxText)
			}
			if item.Text == "" {
				item.Text = strings.TrimSpace(name + " " + message)
			}
			if len(item.Text) > MaxText {
				return ErrLimit
			}
		case "display_data", "execute_result":
			err = fields(data, func(mime string, value span) error {
				var err error
				switch mime {
				case "text/plain":
					item.Text, err = multiline(value.value(data), MaxText)
				case "image/png":
					item.PNG, err = multiline(value.value(data), MaxBytes)
				}
				return err
			})
			item.Unsupported = item.PNG == "" && item.Text == ""
		default:
			item.Unsupported = true
		}
		items = append(items, item)
		return err
	})
	return items, err
}

// Result contains just the outputs produced by one explicit execution.
type Result struct {
	Count       int
	Text, Error string
	DisplayText string // A passive text/plain alternative for other notebook readers.
	Images      [][]byte
}

func (result Result) encode() (string, error) {
	if result.Count <= 0 || len(result.Text)+len(result.Error)+len(result.DisplayText) > MaxText || len(result.Images) > MaxOutputs-2 {
		return "", ErrLimit
	}
	items := make([]map[string]any, 0, len(result.Images)+2)
	if result.Text != "" {
		items = append(items, map[string]any{"output_type": "stream", "name": "stdout", "text": result.Text})
	}
	size := len(result.Text) + len(result.Error) + len(result.DisplayText)
	pixels := 0
	for _, image := range result.Images {
		picture, err := decodePNG(image)
		if err != nil {
			return "", err
		}
		pixels += picture.Bounds().Dx() * picture.Bounds().Dy()
		if pixels > 4*MaxPixels {
			return "", ErrLimit
		}
		size += base64.StdEncoding.EncodedLen(len(image))
		if size > MaxBytes {
			return "", ErrLimit
		}
		items = append(items, map[string]any{"output_type": "display_data", "metadata": struct{}{}, "data": map[string][]byte{"image/png": image}})
	}
	if result.Error != "" {
		items = append(items, map[string]any{"output_type": "error", "ename": "Error", "evalue": result.Error, "traceback": []string{result.Error}})
	}
	if result.DisplayText != "" {
		items = append(items, map[string]any{"output_type": "display_data", "metadata": struct{}{}, "data": map[string]string{"text/plain": result.DisplayText}})
	}
	if len(items) > MaxOutputs {
		return "", ErrLimit
	}
	data, err := json.Marshal(items)
	return string(data), err
}

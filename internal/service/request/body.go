package request

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/runbrick/reva/internal/model"
)

type bodyFactory func() (io.ReadCloser, string, int64, error)

func newBodyFactory(body model.Body) bodyFactory {
	boundary := ""
	if body.Mode == model.BodyFormData {
		boundary = multipart.NewWriter(io.Discard).Boundary()
	}
	return func() (io.ReadCloser, string, int64, error) {
		switch body.Mode {
		case "", model.BodyNone:
			return nil, "", 0, nil
		case model.BodyJSON:
			if len(body.Text) == 0 {
				return http.NoBody, "application/json", 0, nil
			}
			return io.NopCloser(strings.NewReader(body.Text)), "application/json", int64(len(body.Text)), nil
		case model.BodyRaw:
			contentType := body.ContentType
			if contentType == "" {
				contentType = "text/plain"
			}
			if len(body.Text) == 0 {
				return http.NoBody, contentType, 0, nil
			}
			return io.NopCloser(strings.NewReader(body.Text)), contentType, int64(len(body.Text)), nil
		case model.BodyURLEncoded:
			values := make(url.Values)
			for _, row := range body.URLEncoded {
				if !row.Disabled && row.Key != "" {
					values.Add(row.Key, row.Value)
				}
			}
			encoded := values.Encode()
			if len(encoded) == 0 {
				return http.NoBody, "application/x-www-form-urlencoded", 0, nil
			}
			return io.NopCloser(strings.NewReader(encoded)), "application/x-www-form-urlencoded", int64(len(encoded)), nil
		case model.BodyBinary:
			file, size, err := openUpload(body.FilePath)
			if err != nil {
				return nil, "", 0, err
			}
			if size == 0 {
				_ = file.Close()
				return http.NoBody, "application/octet-stream", 0, nil
			}
			return file, "application/octet-stream", size, nil
		case model.BodyFormData:
			return multipartBody(body.Form, boundary)
		default:
			return nil, "", 0, fmt.Errorf("unsupported body mode %q", body.Mode)
		}
	}
}

func openUpload(path string) (*os.File, int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, 0, fmt.Errorf("open upload file %q: %w", path, err)
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		file.Close()
		if err != nil {
			return nil, 0, fmt.Errorf("stat upload file %q: %w", path, err)
		}
		return nil, 0, fmt.Errorf("upload file %q is not a regular file", path)
	}
	return file, info.Size(), nil
}

// multipartBody buffers only the multipart framing and text fields. File
// contents are read directly by the transport, without a producer goroutine.
func multipartBody(fields []model.FormField, boundary string) (io.ReadCloser, string, int64, error) {
	var framing bytes.Buffer
	writer := multipart.NewWriter(&framing)
	if err := writer.SetBoundary(boundary); err != nil {
		return nil, "", 0, err
	}
	stream := &uploadStream{}
	var readers []io.Reader
	var totalSize int64
	flush := func() {
		if framing.Len() > 0 {
			s := framing.String()
			totalSize += int64(len(s))
			readers = append(readers, strings.NewReader(s))
			framing.Reset()
		}
	}
	for _, field := range fields {
		if field.Disabled || field.Key == "" {
			continue
		}
		if !field.File {
			if err := writer.WriteField(field.Key, field.Value); err != nil {
				stream.Close()
				return nil, "", 0, err
			}
			continue
		}
		file, size, err := openUpload(field.Value)
		if err != nil {
			stream.Close()
			return nil, "", 0, err
		}
		stream.files = append(stream.files, file)
		if _, err := writer.CreateFormFile(field.Key, filepath.Base(field.Value)); err != nil {
			stream.Close()
			return nil, "", 0, err
		}
		flush()
		totalSize += size
		readers = append(readers, file)
	}
	if err := writer.Close(); err != nil {
		stream.Close()
		return nil, "", 0, err
	}
	flush()
	stream.Reader = io.MultiReader(readers...)
	return stream, writer.FormDataContentType(), totalSize, nil
}

type uploadStream struct {
	io.Reader
	files []*os.File
}

func (s *uploadStream) Close() error {
	var err error
	for _, file := range s.files {
		err = errors.Join(err, file.Close())
	}
	return err
}

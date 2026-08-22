package export

import (
	"archive/zip"
	"io"
	"strings"
)

func WriteZip(w io.Writer, entries []Entry) error {
	zw := zip.NewWriter(w)
	for _, e := range entries {
		name := e.Name
		if e.Dir {
			if !strings.HasSuffix(name, "/") {
				name += "/"
			}
			h := &zip.FileHeader{Name: name, Method: zip.Store}
			if _, err := zw.CreateHeader(h); err != nil {
				_ = zw.Close()
				return err
			}
			continue
		}
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		fw, err := zw.CreateHeader(h)
		if err != nil {
			_ = zw.Close()
			return err
		}
		if _, err := fw.Write(e.Body); err != nil {
			_ = zw.Close()
			return err
		}
	}
	return zw.Close()
}

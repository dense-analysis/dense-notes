package mobile

import (
	"io"
	"os"
	"strings"
	"testing"

	"dense.notes/packages/notebook"
)

func TestImportDocument(t *testing.T) {
	open := func() *Client {
		client, err := Open(t.TempDir(), []byte("phone import test"), true, offline{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(client.Close)
		return client
	}
	from := open()
	n := notebook.New("Trip")
	n.Text = "京都"
	if _, err := from.Save(encode(n)); err != nil {
		t.Fatal(err)
	}
	sink := &zipSink{}
	if err := from.ExportPlaintext(sink); err != nil {
		t.Fatal(err)
	}
	for _, pipe := range []bool{false, true} {
		var file *os.File
		var err error
		if pipe {
			var writer *os.File
			file, writer, err = os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			go func() {
				defer writer.Close()
				_, _ = writer.Write(sink.Bytes())
			}()
		} else {
			file, err = os.CreateTemp(t.TempDir(), "archive")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = file.Write(sink.Bytes()); err != nil {
				t.Fatal(err)
			}
		}
		t.Cleanup(func() { file.Close() })
		client := open()
		progress := &zipSink{}
		summary, err := client.ImportPlaintext(int64(file.Fd()), progress)
		if err != nil || !strings.Contains(summary, "Added 1") || !strings.Contains(client.Note("All notes", n.ID), n.Text) {
			t.Fatal("import failed", pipe, summary, err)
		}
		if last := progress.progress[len(progress.progress)-1]; last != [2]int64{2, 2} {
			t.Fatal("progress", last)
		}
		if _, err := file.Stat(); err != nil {
			t.Fatal("closed caller's file", err)
		}
		if !pipe {
			if pos, err := file.Seek(0, io.SeekCurrent); err != nil || pos != int64(sink.Len()) {
				t.Fatal("changed caller's offset", err, pos)
			}
		}
	}
	for _, bad := range []int64{-1, 1 << 32} {
		if _, err := from.ImportPlaintext(bad, nil); err == nil {
			t.Fatal("accepted invalid descriptor")
		}
	}
}

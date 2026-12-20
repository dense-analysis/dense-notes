package mobile

import (
	"encoding/json"
	"testing"

	"dense.notes/packages/markdown"
)

func TestMoveImageUTF16(t *testing.T) {
	const pic = "![🏞](" + "images/4978f372-65ec-4cc4-8823-f87c7ebacd20.png" + " \"width=55%\")"
	const source = "🌳\r\n\r\n" + pic + "\r\n\r\nCafé 🫖"
	var blocks []markdown.Block
	if err := json.Unmarshal([]byte(Parse(source)), &blocks); err != nil || len(blocks) != 3 || blocks[1].Start != 6 {
		t.Fatal("invalid UTF-16 block offsets", err, blocks)
	}
	move := func(text string, start, target int64) markdown.Edit {
		t.Helper()
		var edit markdown.Edit
		if err := json.Unmarshal([]byte(MoveImage(text, start, target)), &edit); err != nil {
			t.Fatal(err)
		}
		return edit
	}
	eof := int64(blocks[2].End)
	down := move(source, 6, eof)
	if down.Text != "🌳\r\n\r\nCafé 🫖\r\n\r\n"+pic || down.Start != 17 || down.End != 17 {
		t.Fatalf("wrong UTF-16 destination: %+v", down)
	}
	if got := move(down.Text, int64(down.Start), 6); got.Text != source || got.Start != 6 || got.End != 6 {
		t.Fatalf("reverse drag changed text or position: %+v", got)
	}
	for _, target := range []int64{-1, 1, 3, eof - 1, eof + 1, 1 << 40} {
		if got := move(source, 6, target); got.Text != source {
			t.Fatalf("rounded stale UTF-16 offset %d: %+v", target, got)
		}
	}
	if got := move(pic+"\n\n🍵", -1, int64(utf16Length(pic)+4)); got.Text != pic+"\n\n🍵" {
		t.Fatal("negative image offset moved first picture")
	}
}

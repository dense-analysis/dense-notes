package markdown

import (
	"slices"
	"strings"
	"testing"
)

const testImage = "images/4978f372-65ec-4cc4-8823-f87c7ebacd20.png"

func TestManagedImages(t *testing.T) {
	first := InsertImage("🌳\nAfter", 0, len("🌳"), testImage)
	secondPath := strings.Replace(testImage, ".png", ".jpg", 1)
	second := InsertImage(first.Text, first.End, first.End, secondPath)
	blocks := Parse(second.Text)
	if len(blocks) != 4 || blocks[0].Kind != "paragraph" || blocks[3].Kind != "paragraph" ||
		blocks[1].Kind != "image" || blocks[1].Image != testImage || blocks[1].Width != 100 ||
		blocks[1].Start != first.Start || second.Start != blocks[2].Start || blocks[2].Image != secondPath {
		t.Fatalf("inserting images: %q, %#v", second.Text, blocks)
	}
	if got := Images(second.Text + first.Text); !slices.Equal(got, []string{testImage, secondPath}) {
		t.Fatalf("references: %q", got)
	}
	next := ResizeImage(second.Text, blocks[1].Start, 75)
	if next.Text != strings.Replace(second.Text, "width=100%", "width=75%", 1) || Parse(next.Text)[1].Width != 75 {
		t.Fatalf("resize: %q", next.Text)
	}
	const inline = "here ![sun **rise**](" + testImage + ") more"
	r := Parse(inline)[0].Runs[1]
	if r.Start != len("here ") || r.Image != testImage || r.Text != "sun rise" || r.Width != 100 {
		t.Fatalf("inline image: %#v", r)
	}
	if resized := ResizeImage(inline, r.Start, 50); resized.Text != strings.Replace(inline, ")", " \"width=50%\")", 1) {
		t.Fatalf("inline resize without title: %q", resized.Text)
	}
	table := "A | B\n---|---\nx | ![](" + testImage + ")"
	if Parse(table)[0].Rows[1][1][0].Image != testImage || !slices.Equal(Images(table), []string{testImage}) {
		t.Fatal("image in table lost")
	}
}

func TestManagedImagesRejectOtherPaths(t *testing.T) {
	for _, path := range []string{"https://example.org/" + testImage, "/" + testImage, "../" + testImage, testImage + ".exe", "images/../note.md", "file:///" + testImage} {
		source := "![Local](" + path + ")"
		block := Parse(source)[0]
		if block.Kind != "paragraph" || block.Runs[0].Image != "" || len(Images(source)) != 0 ||
			InsertImage("text", 0, 0, path).Text != "text" || ResizeImage(source, 0, 50).Text != source {
			t.Fatalf("accepted path %q", path)
		}
	}
}

func TestDiagramSourceIsNotAnAttachment(t *testing.T) {
	const text = "~~~mermaid\nflowchart LR\nA-->B\n%% ![example](" + testImage + ")\n~~~"
	blocks := Parse(text)
	if len(blocks) != 1 || blocks[0].Kind != "mermaid" || blocks[0].Start != 0 || blocks[0].End != len(text) || len(Images(text)) != 0 {
		t.Fatal("diagram contains a link example, not an embedded picture", blocks)
	}
	ref := text + "\n\n![Day trip][lake]\n\n[lake]: " + testImage
	if !slices.Equal(Images(ref), []string{testImage}) {
		t.Fatal("missed a linked image")
	}
}

func TestInsertPictureFromStructuredBlock(t *testing.T) {
	for _, source := range []string{
		"| Name | Date |\n| --- | --- |\n| Name | One |\n| Row | Two |",
		"```mermaid\nflowchart LR\nName --> Code\n```",
		"~~~go\nvar Name = 1\n~~~",
		"```mermaid\nflowchart LR\nName --> Code",
	} {
		pos := strings.Index(source, "Name")
		next := InsertImage(source, pos, pos, testImage)
		if !strings.Contains(next.Text, source) || !slices.Equal(Images(next.Text), []string{testImage}) ||
			!strings.HasPrefix(next.Text[next.Start:], "![Image]") {
			t.Errorf("broke the original block or hid the image inside it: %q", next.Text)
		}
	}
}

func TestMoveImagePreservesMarkdown(t *testing.T) {
	const pic = "  ![**Café** 🌄](" + testImage + "   'width=67%')  "
	const other = "![Other](" + testImage + ")"
	const title = "![Trip](" + testImage + " \"Our canoe\")"
	for _, test := range []struct {
		name, source, want string
		target             int
	}{
		{"first", "A\n\n" + pic + "\n\nB", pic + "\n\nA\n\nB", 0},
		{"last", "A\n\n" + pic + "\n\nB", "A\n\nB\n\n" + pic, len("A\n\n" + pic + "\n\nB")},
		{"before line", "A\nB\n" + pic, "A\n" + pic + "\nB", len("A\n")},
		{"after line", "A\nB\n" + pic, "A\n" + pic + "\nB", len("A")},
		{"before next", pic + "\n\nA\n\nB", "A\n\n" + pic + "\n\nB", len(pic + "\n\nA\n\n")},
		{"after next", pic + "\n\nA\n\nB", "A\n\n" + pic + "\n\nB", len(pic + "\n\nA")},
		{"adjacent", pic + "\n" + other, other + "\n" + pic, len(pic + "\n" + other)},
		{"reverse adjacent", other + "\n" + pic, pic + "\n" + other, 0},
		{"CRLF", pic + "\r\n\r\n- [x] Café\r\n- [ ] 茶\r\n", "- [x] Café\r\n- [ ] 茶\r\n\r\n" + pic + "\r\n", len(pic + "\r\n\r\n- [x] Café\r\n- [ ] 茶")},
		{"blank lines", "\nA  \n \t\n" + pic + "\n\nB\n", "\n" + pic + "\n\nA  \n \t\nB\n", 0},
		{"custom title", "A\nB\n\n" + title, "A\n\n" + title + "\n\nB", 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			raw := pic
			if strings.Contains(test.source, title) {
				raw = title
			}
			next := MoveImage(test.source, strings.Index(test.source, raw), test.target)
			if next.Text != test.want || next.Start != strings.Index(test.want, raw) || next.End != next.Start {
				t.Fatalf("got %+v (%q), want %q", next, next.Text, test.want)
			}
			for _, b := range Parse(next.Text) {
				if b.Kind == "image" && b.Start == next.Start && b.Image == testImage && (raw != pic || b.Width == 67) {
					return
				}
			}
			t.Fatal("moved picture no longer editable")
		})
	}
}

func TestMoveImageAcrossStructuredBlocks(t *testing.T) {
	const pic = "![Photo](" + testImage + ")"
	for _, block := range []string{
		"| Column |\n| --- |\n| row |",
		"| Column |\r\n| --- |",
		"~~~go\nvar column = 1\n~~~",
		"```mermaid\r\nflowchart LR\r\nA --> B\r\n```",
		"Title\n=====",
	} {
		nl := newline(block)
		before := pic + nl + nl + "Intro" + nl + nl + block
		after := "Intro" + nl + nl + block + nl + nl + pic
		start := strings.Index(before, block)
		for _, target := range []int{start + strings.Index(block, "\n") + 1, len(before)} {
			placed := MoveImage(before, 0, target)
			if placed.Text != after || placed.Start != strings.Index(after, pic) || placed.End != placed.Start {
				t.Errorf("drop at %d split or hid %q: %q", target, block, placed.Text)
			}
		}
		up := MoveImage(after, strings.Index(after, pic), strings.Index(after, block))
		if up.Text != "Intro"+nl+nl+pic+nl+nl+block || up.Start != len("Intro"+nl+nl) {
			t.Errorf("drop before %q placed it after: %q", block, up.Text)
		}
	}
	// GFM consumes a single newline followed by a picture as a body row.
	table := "A|B\n---|---\n1|2"
	source := pic + "\n" + table
	if got := MoveImage(source, 0, len(source)); got.Text != table+"\n\n"+pic || len(Parse(got.Text)[0].Rows) != 2 {
		t.Fatalf("turned picture into another table row: %q", got.Text)
	}
	for _, end := range []string{"", "\n"} {
		open := "```mermaid\nflowchart LR\nA-->B" + end
		source := pic + "\n\nIntro\n\n" + open
		if got := MoveImage(source, 0, len(source)); got.Text != "Intro\n\n"+pic+"\n\n"+open {
			t.Fatalf("hid picture in unclosed fence: %q", got.Text)
		}
	}
}

func TestMoveImageNoOp(t *testing.T) {
	const pic = "![Photo](" + testImage + ")"
	source := "🌳 text\r\n\r\n" + pic + "\r\n\r\nEnd"
	start := strings.Index(source, pic)
	for _, target := range []int{-1, 1, len("🌳 t"), len("🌳 text\r"), start - 4, start, start + 1, start + len(pic), start + len(pic) + 4, len(source) + 1} {
		if got := MoveImage(source, start, target); got != (Edit{source, start, start}) {
			t.Errorf("unexpected change at %d: %+v", target, got)
		}
	}
	for _, start := range []int{-1, 0, 1, start + 1, len(source), len(source) + 1} {
		if got := MoveImage(source, start, len(source)); got.Text != source {
			t.Errorf("stale image offset changed text: %q", got.Text)
		}
	}
	for _, s := range []string{"here " + pic + "\n\nEnd", "~~~\n" + pic + "\n~~~\n\nEnd", "A|B\n-|--\n" + pic + "|2\n\nEnd", "![Photo](https://example.org/" + testImage + ")\n\nEnd"} {
		if got := MoveImage(s, strings.Index(s, "!["), len(s)); got.Text != s {
			t.Errorf("moved a non-block picture: %q", got.Text)
		}
	}
}

func FuzzMoveImage(f *testing.F) {
	f.Add("\r \n", " ", 30)
	f.Add("A\r\n\r\n", "\r\n\r\nB", 0)
	f.Add("", "\n\n```mermaid\nA-->B", 72)
	f.Add("👋\n", "\nA|B\n---|---", 5)
	f.Fuzz(func(t *testing.T, left, right string, target int) {
		const pic = "![Moved](" + testImage + ")"
		source := left + pic + right
		for _, at := range []int{target, 0, len(source)} {
			got := MoveImage(source, len(left), at)
			if got.Text == source {
				continue
			}
			if got.Start < 0 || got.End != got.Start || got.Start > len(got.Text) || !strings.HasPrefix(got.Text[got.Start:], pic) ||
				strings.Count(got.Text, pic) != strings.Count(source, pic) {
				t.Fatalf("invalid move to %d in %q: %+v", at, source, got)
			}
		}
	})
}

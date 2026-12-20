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
